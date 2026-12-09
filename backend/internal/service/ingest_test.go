package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const dev domain.DeviceID = "vv-a1b2c3d4e5f6"

var t0 = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

type harness struct {
	store *memStore
	rec   *recorder
	clock time.Time
	svc   *Ingest
	seq   uint64
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		store: newStore(domain.Device{ID: dev, RoomID: "bedroom", State: domain.DeviceActive}),
		rec:   &recorder{},
		clock: t0,
	}
	h.svc = NewIngest(h.store, h.rec, h.rec, domain.DefaultThresholds(), 30*time.Second,
		func() time.Time { return h.clock }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return h
}

// send publishes one reading with the given CO2, advancing the clock 30 s.
func (h *harness) send(t *testing.T, co2 float64) {
	t.Helper()
	h.seq++
	r := domain.Reading{Device: dev, Seq: h.seq, MeasuredAt: h.clock, CO2: co2, PM25: 3, TemperatureC: 21, HumidityPct: 40}
	if err := h.svc.Handle(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	h.clock = h.clock.Add(30 * time.Second)
}

func TestHandleStoresAndPublishes(t *testing.T) {
	h := newHarness(t)
	h.send(t, 600)
	if len(h.store.readings[dev]) != 1 || !h.store.devices[dev].LastSeen.Equal(t0) {
		t.Fatal("reading not stored or device not marked seen")
	}
	if !slices.Equal(h.rec.types(), []domain.EventType{domain.EventReading}) {
		t.Fatalf("events: %v", h.rec.types())
	}
}

func TestHandleIgnoresDuplicate(t *testing.T) {
	h := newHarness(t)
	r := domain.Reading{Device: dev, Seq: 7, MeasuredAt: t0, CO2: 600, TemperatureC: 21, HumidityPct: 40}
	for range 2 {
		if err := h.svc.Handle(context.Background(), r); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.store.readings[dev]) != 1 || len(h.rec.events) != 1 {
		t.Fatalf("duplicate processed: %d readings, %d events", len(h.store.readings[dev]), len(h.rec.events))
	}
}

func TestHandleRejects(t *testing.T) {
	h := newHarness(t)
	h.store.devices["vv-000000000000"] = domain.Device{ID: "vv-000000000000", State: domain.DeviceRevoked}
	cases := map[string]struct {
		r    domain.Reading
		want error
	}{
		"invalid": {domain.Reading{Device: dev, Seq: 1, MeasuredAt: t0, CO2: -5}, domain.ErrInvalidReading},
		"unknown": {domain.Reading{Device: "vv-ffffffffffff", Seq: 1, MeasuredAt: t0}, domain.ErrUnknownDevice},
		"revoked": {domain.Reading{Device: "vv-000000000000", Seq: 1, MeasuredAt: t0}, domain.ErrDeviceRevoked},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if err := h.svc.Handle(context.Background(), c.r); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
	if len(h.rec.events) != 0 {
		t.Fatal("rejected reading published")
	}
}

func TestSustainedBreachOpensOneAlertThenClears(t *testing.T) {
	h := newHarness(t)
	for range 8 {
		h.send(t, 1200)
	}
	open, _ := h.store.Alerts().ListOpen(context.Background())
	if len(open) != 1 || open[0].Metric != domain.CO2 || open[0].Value != 1200 {
		t.Fatalf("open alerts: %+v", open)
	}
	for range 5 {
		h.send(t, 850)
	}
	open, _ = h.store.Alerts().ListOpen(context.Background())
	if len(open) != 0 || len(h.rec.notified) != 2 {
		t.Fatalf("open=%d notified=%d", len(open), len(h.rec.notified))
	}
}

func TestWarmUpReadingsDoNotAlert(t *testing.T) {
	h := newHarness(t)
	for range 8 {
		h.seq++
		r := domain.Reading{Device: dev, Seq: h.seq, MeasuredAt: h.clock, CO2: 3000, TemperatureC: 21, HumidityPct: 40, WarmingUp: true}
		if err := h.svc.Handle(context.Background(), r); err != nil {
			t.Fatal(err)
		}
		h.clock = h.clock.Add(30 * time.Second)
	}
	if len(h.store.alerts) != 0 {
		t.Fatal("warm-up reading raised an alert")
	}
}

func TestFailedTransactionKeepsTrackerState(t *testing.T) {
	h := newHarness(t)
	for range 4 {
		h.send(t, 1200)
	}
	h.store.failOn = "Open"
	h.seq++
	err := h.svc.Handle(context.Background(), domain.Reading{Device: dev, Seq: h.seq, MeasuredAt: h.clock, CO2: 1200, TemperatureC: 21, HumidityPct: 40})
	if !errors.Is(err, errBoom) {
		t.Fatalf("want errBoom, got %v", err)
	}
	if len(h.store.readings[dev]) != 4 {
		t.Fatal("reading from failed transaction was kept")
	}
	// Retrying the same reading must now open the alert: the tracker did not
	// advance past the failed attempt.
	h.store.failOn = ""
	if err := h.svc.Handle(context.Background(), domain.Reading{Device: dev, Seq: h.seq, MeasuredAt: h.clock, CO2: 1200, TemperatureC: 21, HumidityPct: 40}); err != nil {
		t.Fatal(err)
	}
	if len(h.store.alerts) != 1 {
		t.Fatalf("alerts after retry: %d", len(h.store.alerts))
	}
}

func TestRepositoryErrorsPropagate(t *testing.T) {
	for _, method := range []string{"Get", "Add", "MarkSeen"} {
		t.Run(method, func(t *testing.T) {
			h := newHarness(t)
			h.store.failOn = method
			err := h.svc.Handle(context.Background(), domain.Reading{Device: dev, Seq: 1, MeasuredAt: t0, TemperatureC: 21, HumidityPct: 40})
			if !errors.Is(err, errBoom) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestOfflineAlertOpensAndClears(t *testing.T) {
	h := newHarness(t)
	h.send(t, 600)
	ctx := context.Background()

	h.clock = t0.Add(90 * time.Second)
	if err := h.svc.CheckOffline(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.store.alerts) != 0 {
		t.Fatal("offline too early")
	}
	h.clock = t0.Add(91 * time.Second)
	for range 2 { // second check must not open a duplicate
		if err := h.svc.CheckOffline(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.store.alerts) != 1 || h.store.alerts[0].Metric != domain.Offline {
		t.Fatalf("alerts: %+v", h.store.alerts)
	}
	h.send(t, 600)
	if h.store.alerts[0].IsOpen() {
		t.Fatal("offline alert not cleared by new reading")
	}
}

func TestCheckOfflineErrors(t *testing.T) {
	for _, method := range []string{"ListActive", "Open"} {
		h := newHarness(t)
		h.send(t, 600)
		h.clock = t0.Add(time.Hour)
		h.store.failOn = method
		if err := h.svc.CheckOffline(context.Background()); !errors.Is(err, errBoom) {
			t.Fatalf("%s: got %v", method, err)
		}
	}
}

func TestClearFailureRollsBack(t *testing.T) {
	h := newHarness(t)
	h.send(t, 600)
	h.clock = t0.Add(time.Hour)
	if err := h.svc.CheckOffline(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.store.failOn = "Clear"
	h.seq++
	err := h.svc.Handle(context.Background(), domain.Reading{Device: dev, Seq: h.seq, MeasuredAt: h.clock, TemperatureC: 21, HumidityPct: 40})
	if !errors.Is(err, errBoom) {
		t.Fatalf("got %v", err)
	}
}

func TestRestoreReopensTrackers(t *testing.T) {
	h := newHarness(t)
	h.store.alerts = []domain.Alert{{ID: 1, Device: dev, Metric: domain.CO2, Value: 1200, OpenedAt: t0}}
	if err := h.svc.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		h.send(t, 850)
	}
	if h.store.alerts[0].IsOpen() || len(h.store.alerts) != 1 {
		t.Fatalf("restored alert not cleared once: %+v", h.store.alerts)
	}
	h.store.failOn = "ListOpen"
	if err := h.svc.Restore(context.Background()); !errors.Is(err, errBoom) {
		t.Fatalf("got %v", err)
	}
}

func TestNotifierFailureDoesNotFailIngest(t *testing.T) {
	h := newHarness(t)
	h.rec.notifyErr = errors.New("fcm down")
	for range 5 {
		h.send(t, 1200)
	}
	if len(h.store.alerts) != 1 {
		t.Fatal("alert not stored when push failed")
	}
}
