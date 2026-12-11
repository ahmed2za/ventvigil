package postgres_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ahmed2za/ventvigil/backend/internal/adapter/postgres"
	"github.com/ahmed2za/ventvigil/backend/internal/domain"
	"github.com/ahmed2za/ventvigil/backend/internal/service"
)

const dev domain.DeviceID = "vv-a1b2c3d4e5f6"

var t0 = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

// setup gives each test a freshly migrated database: down to zero, then up,
// so every run also proves the down migration works.
func setup(t *testing.T) (*pgxpool.Pool, *postgres.Store) {
	t.Helper()
	url := os.Getenv("VENTVIGIL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("VENTVIGIL_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.MigrateDownAll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := postgres.MigrateUp(ctx, pool); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO rooms VALUES ('bedroom', 'Bedroom');
		INSERT INTO devices (id, room_id, state) VALUES ('vv-a1b2c3d4e5f6', 'bedroom', 'active'),
		('vv-000000000000', 'bedroom', 'revoked')`)
	if err != nil {
		t.Fatal(err)
	}
	return pool, postgres.NewStore(pool)
}

func reading(seq uint64, at time.Time, co2 float64) domain.Reading {
	return domain.Reading{Device: dev, Seq: seq, MeasuredAt: at, CO2: co2, PM25: 4, TemperatureC: 21, HumidityPct: 40}
}

func TestMigrationsRoundTrip(t *testing.T) {
	pool, _ := setup(t)
	ctx := context.Background()
	if err := postgres.MigrateDownAll(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var tables int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Fatalf("%d tables left after down", tables)
	}
	if err := postgres.MigrateUp(ctx, pool); err != nil {
		t.Fatal(err)
	}
}

func TestDevices(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	err := store.Do(ctx, func(tx domain.Tx) error {
		if _, err := tx.Devices().Get(ctx, "vv-ffffffffffff"); !errors.Is(err, domain.ErrUnknownDevice) {
			t.Errorf("unknown device: %v", err)
		}
		h := domain.Health{FirmwareVersion: "1.2.0", UptimeS: 99, FreeHeapBytes: 120_000, RSSI: -61, ResetReason: "poweron", Buffered: 3}
		if err := tx.Devices().MarkSeen(ctx, dev, t0, h); err != nil {
			return err
		}
		d, err := tx.Devices().Get(ctx, dev)
		if err != nil {
			return err
		}
		if !d.LastSeen.Equal(t0) || d.Health != h || d.RoomID != "bedroom" {
			t.Errorf("device: %+v", d)
		}
		active, err := tx.Devices().ListActive(ctx)
		if len(active) != 1 || active[0].ID != dev {
			t.Errorf("active: %+v", active)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReadings(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	err := store.Do(ctx, func(tx domain.Tx) error {
		for i, co2 := range []float64{500, 600, 700} {
			fresh, err := tx.Readings().Add(ctx, reading(uint64(i+1), t0.Add(time.Duration(i)*time.Minute), co2), t0)
			if err != nil || !fresh {
				t.Fatalf("add %d: fresh=%v err=%v", i, fresh, err)
			}
		}
		if fresh, err := tx.Readings().Add(ctx, reading(2, t0, 999), t0); err != nil || fresh {
			t.Errorf("duplicate: fresh=%v err=%v", fresh, err)
		}
		latest, err := tx.Readings().Latest(ctx)
		if err != nil || len(latest) != 1 || latest[0].CO2 != 700 {
			t.Errorf("latest: %+v %v", latest, err)
		}
		got, err := tx.Readings().Range(ctx, dev, t0, t0.Add(2*time.Minute))
		if err != nil || len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 2 {
			t.Errorf("range: %+v %v", got, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRoomsDevicesOwnersSessions(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	err := store.Do(ctx, func(tx domain.Tx) error {
		return tx.Rooms().Create(ctx, domain.Room{ID: "kitchen", Name: "Kitchen"})
	})
	if err != nil {
		t.Fatal(err)
	}
	// A failed statement aborts its transaction in PostgreSQL, so the
	// duplicate gets one of its own.
	err = store.Do(ctx, func(tx domain.Tx) error {
		return tx.Rooms().Create(ctx, domain.Room{ID: "kitchen", Name: "Again"})
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate room: %v", err)
	}
	err = store.Do(ctx, func(tx domain.Tx) error {
		rooms, err := tx.Rooms().List(ctx)
		if err != nil || len(rooms) != 2 || rooms[0].Name != "Bedroom" {
			t.Errorf("rooms: %+v %v", rooms, err)
		}
		if err := tx.Devices().Create(ctx, domain.Device{ID: "vv-111111111111", RoomID: "kitchen", State: domain.DeviceActive}); err != nil {
			return err
		}
		all, err := tx.Devices().ListActive(ctx)
		if err != nil || len(all) != 2 {
			t.Errorf("devices: %+v %v", all, err)
		}
		o, err := tx.Owners().Create(ctx, "owner@example.com", "hash")
		if err != nil || o.ID == 0 {
			t.Fatalf("owner: %v", err)
		}
		got, err := tx.Owners().ByEmail(ctx, "owner@example.com")
		if err != nil || got != o {
			t.Errorf("by email: %+v %v", got, err)
		}
		if _, err := tx.Owners().ByEmail(ctx, "nobody@example.com"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("missing owner: %v", err)
		}
		s := domain.Session{ID: "abc", SecretHash: make([]byte, 32), OwnerID: o.ID, ExpiresAt: t0}
		if err := tx.Sessions().Create(ctx, s); err != nil {
			return err
		}
		gs, err := tx.Sessions().Get(ctx, "abc")
		if err != nil || gs.OwnerID != o.ID || !gs.ExpiresAt.Equal(t0) {
			t.Errorf("session: %+v %v", gs, err)
		}
		if err := tx.Sessions().Delete(ctx, "abc"); err != nil {
			return err
		}
		if _, err := tx.Sessions().Get(ctx, "abc"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("deleted session: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPushTokens(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	list := func() (tokens []string) {
		t.Helper()
		if err := store.Do(ctx, func(tx domain.Tx) (err error) {
			tokens, err = tx.PushTokens().ListActive(ctx, t0)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return tokens
	}
	err := store.Do(ctx, func(tx domain.Tx) error {
		o, err := tx.Owners().Create(ctx, "owner@example.com", "hash")
		if err != nil {
			return err
		}
		for id, expires := range map[string]time.Time{"a": t0.Add(time.Hour), "b": t0.Add(time.Hour), "expired": t0} {
			if err := tx.Sessions().Create(ctx, domain.Session{ID: id, SecretHash: make([]byte, 32), OwnerID: o.ID, ExpiresAt: expires}); err != nil {
				return err
			}
		}
		for _, set := range [][2]string{{"a", "first"}, {"a", "second"}, {"b", "third"}, {"expired", "old"}} {
			if err := tx.PushTokens().Set(ctx, set[0], set[1]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := list(); !slices.Equal(got, []string{"second", "third"}) {
		t.Fatalf("after set: %v", got)
	}

	// The phone of session a signs in again as session b.
	err = store.Do(ctx, func(tx domain.Tx) error { return tx.PushTokens().Set(ctx, "b", "second") })
	if got := list(); err != nil || !slices.Equal(got, []string{"second"}) {
		t.Fatalf("after moving: %v %v", got, err)
	}
	err = store.Do(ctx, func(tx domain.Tx) error { return tx.Sessions().Delete(ctx, "b") })
	if got := list(); err != nil || len(got) != 0 {
		t.Fatalf("after sign-out: %v %v", got, err)
	}
	err = store.Do(ctx, func(tx domain.Tx) error { return tx.PushTokens().Set(ctx, "b", "second") })
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("token for a missing session: %v", err)
	}
}

func TestEnrolments(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	hash := func(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }
	set := func(id domain.DeviceID, h []byte) error {
		return store.Do(ctx, func(tx domain.Tx) error { return tx.Enrolments().Set(ctx, id, h, t0) })
	}
	take := func(id domain.DeviceID, h []byte, now time.Time) error {
		return store.Do(ctx, func(tx domain.Tx) error { return tx.Enrolments().Take(ctx, id, h, now) })
	}
	if err := errors.Join(set(dev, hash(1)), set(dev, hash(2))); err != nil {
		t.Fatal(err)
	}
	early := t0.Add(-time.Second)
	for name, err := range map[string]error{
		"replaced":       take(dev, hash(1), early),
		"another device": take("vv-000000000000", hash(2), early),
		"expired":        take(dev, hash(2), t0),
	} {
		if !errors.Is(err, domain.ErrUnauthorized) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := take(dev, hash(2), early); err != nil {
		t.Fatal(err)
	}
	if err := take(dev, hash(2), early); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("taken twice: %v", err)
	}
	if err := set("vv-ffffffffffff", hash(1)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown device: %v", err)
	}
}

func TestRevokedCertificates(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	var before, after, later []string
	err := store.Do(ctx, func(tx domain.Tx) (err error) {
		e := tx.Enrolments()
		err = errors.Join(
			e.AddCertificate(ctx, dev, "a1", t0.Add(time.Hour)),
			e.AddCertificate(ctx, dev, "a2", t0.Add(2*time.Hour)),
			e.Set(ctx, dev, bytes.Repeat([]byte{1}, 32), t0.Add(time.Hour)),
		)
		if err != nil {
			return err
		}
		if before, err = e.Revoked(ctx, t0); err != nil {
			return err
		}
		if err := errors.Join(tx.Devices().Revoke(ctx, dev), e.Cancel(ctx, dev)); err != nil {
			return err
		}
		if err := e.Take(ctx, dev, bytes.Repeat([]byte{1}, 32), t0); !errors.Is(err, domain.ErrUnauthorized) {
			t.Errorf("cancelled code: %v", err)
		}
		if after, err = e.Revoked(ctx, t0); err != nil {
			return err
		}
		later, err = e.Revoked(ctx, t0.Add(time.Hour))
		return err
	})
	if err != nil || len(before) != 0 || !slices.Equal(after, []string{"a1", "a2"}) || !slices.Equal(later, []string{"a2"}) {
		t.Fatalf("before %v, after %v, later %v: %v", before, after, later, err)
	}
	err = store.Do(ctx, func(tx domain.Tx) error { return tx.Devices().Revoke(ctx, "vv-ffffffffffff") })
	if !errors.Is(err, domain.ErrUnknownDevice) {
		t.Errorf("unknown device: %v", err)
	}
}

func TestUpdates(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	rel := domain.Release{Version: "1.1.0", SHA256: strings.Repeat("a", 64), Size: 3, UploadedAt: t0}
	err := store.Do(ctx, func(tx domain.Tx) error {
		if _, err := tx.Rollouts().Latest(ctx); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("no rollout yet: %v", err)
		}
		if _, err := tx.Releases().Image(ctx, rel.SHA256); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("no image yet: %v", err)
		}
		if err := tx.Releases().Add(ctx, rel, []byte("bin")); err != nil {
			return err
		}
		all, err := tx.Releases().List(ctx)
		if err != nil || len(all) != 1 || all[0].Version != "1.1.0" || all[0].Size != 3 {
			t.Errorf("releases: %+v %v", all, err)
		}
		b, err := tx.Releases().Image(ctx, rel.SHA256)
		if string(b) != "bin" {
			t.Errorf("image: %q", b)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Do(ctx, func(tx domain.Tx) error { return tx.Releases().Add(ctx, rel, []byte("bin")) }); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("same release twice: %v", err)
	}

	save := func(r *domain.Rollout) error {
		return store.Do(ctx, func(tx domain.Tx) error { return tx.Rollouts().Save(ctx, r) })
	}
	fleet := []domain.DeviceID{dev}
	r, err := domain.NewRollout("1.1.0", 2, fleet, t0)
	if err != nil {
		t.Fatal(err)
	}
	second := r
	if err := save(&r); err != nil || r.ID == 0 {
		t.Fatalf("id %d: %v", r.ID, err)
	}
	if err := save(&second); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("two running rollouts: %v", err)
	}
	r.Observe(dev, "1.0.0", t0.Add(time.Minute))
	r.Observe(dev, "1.1.0", t0.Add(2*time.Minute))
	if err := r.Advance(fleet); err != nil {
		t.Fatal(err)
	}
	r.Halt()
	if err := save(&r); err != nil {
		t.Fatal(err)
	}
	var got domain.Rollout
	err = store.Do(ctx, func(tx domain.Tx) (err error) {
		got, err = tx.Rollouts().Latest(ctx)
		return err
	})
	if err != nil || got.ID != r.ID || got.Percent != 50 || got.Budget != 2 || got.State != domain.RolloutHalted || !got.StartedAt.Equal(t0) ||
		len(got.Devices) != 1 || got.Devices[0].Outcome != domain.UpdateDone || !got.Devices[0].Seen.Equal(t0.Add(time.Minute)) {
		t.Errorf("%+v %v", got, err)
	}
	got.Devices = nil
	if err := save(&got); err != nil {
		t.Fatal(err)
	}
	err = store.Do(ctx, func(tx domain.Tx) (err error) {
		got, err = tx.Rollouts().Latest(ctx)
		return err
	})
	if err != nil || len(got.Devices) != 0 {
		t.Errorf("dropped device came back: %+v %v", got, err)
	}
	ghost := domain.Rollout{Version: "1.1.0", Percent: 10, State: domain.RolloutRunning, StartedAt: t0,
		Devices: []domain.RolloutDevice{{Device: "vv-ffffffffffff", Outcome: domain.UpdatePending}}}
	if err := save(&ghost); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown device: %v", err)
	}
}

func TestDeviceInUnknownRoom(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	err := store.Do(ctx, func(tx domain.Tx) error {
		return tx.Devices().Create(ctx, domain.Device{ID: "vv-111111111111", RoomID: "attic", State: domain.DeviceActive})
	})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestReadingForUnknownDeviceFails(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	err := store.Do(ctx, func(tx domain.Tx) error {
		r := reading(1, t0, 500)
		r.Device = "vv-ffffffffffff"
		_, err := tx.Readings().Add(ctx, r, t0)
		return err
	})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("foreign key not enforced: %v", err)
	}
}

func TestAlerts(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	err := store.Do(ctx, func(tx domain.Tx) error {
		a, err := tx.Alerts().Open(ctx, domain.Alert{Device: dev, Metric: domain.CO2, Value: 1200, OpenedAt: t0})
		if err != nil || a.ID == 0 || !a.IsOpen() {
			t.Fatalf("open: %+v %v", a, err)
		}
		open, err := tx.Alerts().ListOpen(ctx)
		if err != nil || len(open) != 1 {
			t.Fatalf("list: %+v %v", open, err)
		}
		c, err := tx.Alerts().Clear(ctx, dev, domain.CO2, t0.Add(time.Minute))
		if err != nil || c.IsOpen() || c.ID != a.ID {
			t.Fatalf("clear: %+v %v", c, err)
		}
		if _, err := tx.Alerts().Clear(ctx, dev, domain.CO2, t0); err == nil {
			t.Error("cleared an alert that was not open")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestOnlyOneOpenAlertPerMetric(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	err := store.Do(ctx, func(tx domain.Tx) error {
		a := domain.Alert{Device: dev, Metric: domain.PM25, Value: 40, OpenedAt: t0}
		if _, err := tx.Alerts().Open(ctx, a); err != nil {
			return err
		}
		_, err := tx.Alerts().Open(ctx, a)
		return err
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second open alert: %v", err)
	}
}

func TestFailedUnitOfWorkRollsBack(t *testing.T) {
	pool, store := setup(t)
	ctx := context.Background()
	boom := errors.New("boom")
	err := store.Do(ctx, func(tx domain.Tx) error {
		if _, err := tx.Readings().Add(ctx, reading(1, t0, 500), t0); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM readings`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows after rollback: %d %v", n, err)
	}
	if err := store.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}

// The ingest use case end to end on a real database.
func TestIngestOnPostgres(t *testing.T) {
	_, store := setup(t)
	ctx := context.Background()
	clock := t0
	svc := service.NewIngest(store, nopEvents{}, nopNotifier{}, domain.DefaultThresholds(), 30*time.Second,
		func() time.Time { return clock }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	for i := range 6 {
		if err := svc.Handle(ctx, reading(uint64(i+1), clock, 1300)); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(30 * time.Second)
	}
	var open []domain.Alert
	err := store.Do(ctx, func(tx domain.Tx) (err error) {
		open, err = tx.Alerts().ListOpen(ctx)
		return err
	})
	if err != nil || len(open) != 1 || open[0].Metric != domain.CO2 {
		t.Fatalf("open alerts: %+v %v", open, err)
	}
	if err := svc.Handle(ctx, reading(1, t0, 1300)); err != nil {
		t.Fatalf("duplicate rejected: %v", err)
	}
	if err := svc.Handle(ctx, domain.Reading{Device: "vv-000000000000", Seq: 1, MeasuredAt: t0, TemperatureC: 21}); !errors.Is(err, domain.ErrDeviceRevoked) {
		t.Fatalf("revoked device: %v", err)
	}
}

type nopEvents struct{}

func (nopEvents) Publish(domain.Event) {}

type nopNotifier struct{}

func (nopNotifier) Notify(context.Context, domain.Event) error { return nil }
