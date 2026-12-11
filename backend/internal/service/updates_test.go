package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// fakeVerifier takes the image itself for its version.
type fakeVerifier struct{}

func (fakeVerifier) Verify(image []byte) (string, error) {
	if string(image) == "forged" {
		return "", domain.ErrInvalidImage
	}
	return string(image), nil
}

func TestUpload(t *testing.T) {
	ctx := context.Background()
	u := NewUpdates(newStore(), fakeVerifier{}, func() time.Time { return t0 })
	rel, err := u.Upload(ctx, []byte("1.1.0"))
	if err != nil || rel.Version != "1.1.0" || rel.Size != 5 || !rel.UploadedAt.Equal(t0) {
		t.Fatalf("%+v %v", rel, err)
	}
	if b, err := u.Image(ctx, rel.SHA256); err != nil || string(b) != "1.1.0" {
		t.Errorf("image: %q %v", b, err)
	}
	if all, err := u.Releases(ctx); err != nil || len(all) != 1 {
		t.Errorf("releases: %v %v", all, err)
	}
	for image, want := range map[string]error{
		"1.1.0": domain.ErrConflict, "forged": domain.ErrInvalidImage, "1.1.0-dirty": domain.ErrInvalidImage,
	} {
		if _, err := u.Upload(ctx, []byte(image)); !errors.Is(err, want) {
			t.Errorf("%s: %v", image, err)
		}
	}
	if _, err := u.Image(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown image: %v", err)
	}
	if _, err := NewUpdates(newStore(), nil, nil).Upload(ctx, nil); !errors.Is(err, domain.ErrUpdatesOff) {
		t.Errorf("without a key: %v", err)
	}
}

func TestRolloutFollowsReadings(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	u := NewUpdates(h.store, fakeVerifier{}, func() time.Time { return h.clock })
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		if _, err := u.Upload(ctx, []byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	report := func(version string) error {
		h.seq++
		r := domain.Reading{Device: dev, Seq: h.seq, MeasuredAt: h.clock, CO2: 600, PM25: 3, TemperatureC: 21, HumidityPct: 40}
		r.Health.FirmwareVersion = version
		return h.svc.Handle(ctx, r)
	}
	state := func(want domain.RolloutState) {
		t.Helper()
		if r, err := u.Rollout(ctx); err != nil || r.State != want {
			t.Fatalf("%s, not %s: %v", r.State, want, err)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	start := func(version string, budget int) error {
		_, err := u.Start(ctx, version, budget)
		return err
	}
	advance := func() error {
		_, err := u.Advance(ctx)
		return err
	}
	fails := func(err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%v, not %v", err, want)
		}
	}

	must(report("1.0.0"))
	_, err := u.Offer(ctx, string(dev))
	fails(err, domain.ErrNotFound)
	fails(advance(), domain.ErrNotFound)
	fails(start("9.9.9", 0), domain.ErrNotFound)
	fails(start("1.1.0", -1), domain.ErrInvalidRollout)

	must(start("1.1.0", 0))
	if rel, err := u.Offer(ctx, string(dev)); err != nil || rel.Version != "1.1.0" {
		t.Errorf("offer: %+v %v", rel, err)
	}
	_, err = u.Offer(ctx, "bad")
	fails(err, domain.ErrInvalidDeviceID)
	fails(start("1.2.0", 0), domain.ErrRolloutNotReady)
	must(report("1.0.0"))
	fails(advance(), domain.ErrRolloutNotReady)
	must(report("1.1.0"))
	must(advance())
	must(advance())
	state(domain.RolloutCompleted)

	fails(start("1.0.0", 0), domain.ErrInvalidRollout)
	fails(start("junk", 0), domain.ErrInvalidImage)
	must(start("1.2.0", 0))
	must(report("1.2.0"))
	must(report("1.1.0"))
	state(domain.RolloutHalted)
	_, err = u.Offer(ctx, string(dev))
	fails(err, domain.ErrNotFound)

	must(start("1.2.0", 0))
	_, err = u.Halt(ctx)
	must(err)
	state(domain.RolloutHalted)

	h.store.failOn = "LatestRollout"
	fails(report("1.2.0"), errBoom)
	for _, method := range []string{"LatestRollout", "ListReleases", "ListActive"} {
		h.store.failOn = method
		fails(start("1.2.0", 0), errBoom)
	}
}

func TestRevokeLeavesTheRollout(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	u := NewUpdates(h.store, fakeVerifier{}, func() time.Time { return h.clock })
	if _, err := u.Upload(ctx, []byte("1.1.0")); err != nil {
		t.Fatal(err)
	}
	if _, err := u.Start(ctx, "1.1.0", 0); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.Revoke(ctx, dev); err != nil {
		t.Fatal(err)
	}
	if r, err := u.Rollout(ctx); err != nil || len(r.Devices) != 0 {
		t.Errorf("%+v %v", r, err)
	}
	h.store.failOn = "LatestRollout"
	if err := h.svc.Revoke(ctx, dev); !errors.Is(err, errBoom) {
		t.Errorf("database error: %v", err)
	}
}

func TestRolloutPicksAShareOfTheFleet(t *testing.T) {
	ctx := context.Background()
	store := newStore()
	for i := range 20 {
		id := domain.DeviceID(fmt.Sprintf("vv-%012x", i))
		store.devices[id] = domain.Device{ID: id, State: domain.DeviceActive}
	}
	store.devices["vv-ffffffffffff"] = domain.Device{ID: "vv-ffffffffffff", State: domain.DeviceRevoked}
	u := NewUpdates(store, fakeVerifier{}, func() time.Time { return t0 })
	if _, err := u.Upload(ctx, []byte("1.1.0")); err != nil {
		t.Fatal(err)
	}
	if r, err := u.Start(ctx, "1.1.0", 0); err != nil || len(r.Devices) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
}
