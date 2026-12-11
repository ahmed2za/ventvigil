package domain

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

var rolloutStart = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

func fleetOf(n int) []DeviceID {
	var out []DeviceID
	for i := range n {
		out = append(out, DeviceID(fmt.Sprintf("vv-%012x", i)))
	}
	return out
}

func newRollout(t *testing.T, devices, budget int) Rollout {
	t.Helper()
	r, err := NewRollout("1.1.0", budget, fleetOf(devices), rolloutStart)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"1.2.3", "1.2.3", 0}, {"1.10.0", "1.9.9", 1}, {"0.9.9", "1.0.0", -1}} {
		if got, err := CompareVersions(c.a, c.b); err != nil || got != c.want {
			t.Errorf("%s and %s: %d %v", c.a, c.b, got, err)
		}
	}
	for _, bad := range []string{"", "1", "1.2", "1.2.3.4", "1.2.x", "v1.2.3", "1.2.-3", "1.2.3-dirty", "1.2.99999"} {
		if _, err := CompareVersions(bad, "1.0.0"); !errors.Is(err, ErrInvalidImage) {
			t.Errorf("%q: %v", bad, err)
		}
		if _, err := CompareVersions("1.0.0", bad); !errors.Is(err, ErrInvalidImage) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestRolloutStages(t *testing.T) {
	r := newRollout(t, 10, 0)
	first := r.Devices[0].Device
	update := func() {
		for _, d := range slices.Clone(r.Devices) {
			r.Observe(d.Device, "1.1.0", rolloutStart.Add(time.Minute))
		}
	}
	stay := func(why string) {
		t.Helper()
		if err := r.Advance(fleetOf(10)); !errors.Is(err, ErrRolloutNotReady) {
			t.Fatalf("%s: %v", why, err)
		}
	}
	advance := func(devices int) {
		t.Helper()
		if err := r.Advance(fleetOf(10)); err != nil || len(r.Devices) != devices || r.Devices[0].Device != first {
			t.Fatalf("%v %+v", err, r.Devices)
		}
	}

	if len(r.Devices) != 1 {
		t.Fatalf("first stage: %+v", r.Devices)
	}
	stay("nothing has updated")
	if !r.Observe(first, "1.0.0", rolloutStart) || r.Observe(first, "1.0.0", rolloutStart) {
		t.Fatal("only the first sight of a device is news")
	}
	stay("a device is still updating")
	update()
	advance(5)
	stay("the new devices have not updated")
	update()
	advance(10)
	stay("there is no further stage")
	update()
	if r.State != RolloutCompleted {
		t.Errorf("state %s", r.State)
	}
}

func TestRolloutAdvancesPastOfflineDevices(t *testing.T) {
	r := newRollout(t, 20, 0)
	r.Observe(r.Devices[0].Device, "1.1.0", rolloutStart)
	if err := r.Advance(fleetOf(20)); err != nil {
		t.Fatal(err)
	}
}

func TestRolloutCompletesWithNothingLeftToUpdate(t *testing.T) {
	r := newRollout(t, 1, 0)
	r.Observe(r.Devices[0].Device, "1.1.0", rolloutStart)
	if err := errors.Join(r.Advance(fleetOf(1)), r.Advance(fleetOf(1))); err != nil || r.State != RolloutCompleted {
		t.Fatalf("%s %v", r.State, err)
	}
}

func TestRolloutHaltsOverBudget(t *testing.T) {
	r := newRollout(t, 20, 1)
	a, b := r.Devices[0].Device, r.Devices[1].Device
	for _, id := range []DeviceID{a, b} {
		if !r.Offers(id) {
			t.Fatal("not offered")
		}
		r.Observe(id, "1.0.0", rolloutStart)
	}
	r.Observe(a, "1.0.0", rolloutStart.Add(UpdateDeadline-time.Second))
	if r.Devices[0].Outcome != UpdatePending {
		t.Fatal("failed before the deadline")
	}
	r.Observe(a, "1.0.0", rolloutStart.Add(UpdateDeadline))
	if r.State != RolloutRunning || r.Offers(a) || !r.Offers(b) {
		t.Fatalf("after one failure: %+v", r)
	}
	r.Observe(b, "1.1.0", rolloutStart)
	r.Observe(b, "1.0.0", rolloutStart)
	if r.State != RolloutHalted || r.Offers(b) {
		t.Fatalf("after a device went back: %+v", r)
	}
	if err := r.Advance(fleetOf(20)); !errors.Is(err, ErrRolloutNotReady) {
		t.Errorf("advanced a halted rollout: %v", err)
	}
	if r.Observe(a, "1.1.0", rolloutStart) {
		t.Error("a halted rollout still changes")
	}
}

// The deadline counts from when a device is first heard, so one that was
// switched off at the start is not blamed for it.
func TestRolloutWaitsForOfflineDevice(t *testing.T) {
	r := newRollout(t, 1, 0)
	r.Observe(r.Devices[0].Device, "1.0.0", rolloutStart.Add(24*time.Hour))
	if r.Devices[0].Outcome != UpdatePending {
		t.Fatal("failed on its first reading")
	}
}

func TestRolloutDropsRevokedDevice(t *testing.T) {
	r := newRollout(t, 2, 0)
	stuck := r.Devices[0].Device
	r.Observe(stuck, "1.0.0", rolloutStart)
	if !r.Drop(stuck) || r.Drop(stuck) || r.Offers(stuck) {
		t.Fatalf("%+v", r)
	}
	rest := slices.DeleteFunc(fleetOf(2), func(id DeviceID) bool { return id == stuck })
	if err := errors.Join(r.Advance(rest), r.Advance(rest)); !errors.Is(err, ErrRolloutNotReady) {
		t.Fatalf("skipped the device it just picked: %v", err)
	}
	if r.Drop(rest[0]); len(r.Devices) != 0 || r.State != RolloutRunning {
		t.Fatalf("%+v", r)
	}
	if err := r.Advance(nil); err != nil || r.State != RolloutCompleted || r.Drop(stuck) {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestRolloutIgnoresOthers(t *testing.T) {
	r := newRollout(t, 1, 0)
	if r.Observe("vv-ffffffffffff", "1.1.0", rolloutStart) || r.Offers("vv-ffffffffffff") {
		t.Error("a device that was not picked matters")
	}
	r.Halt()
	if r.State != RolloutHalted {
		t.Error("not halted")
	}
	for _, c := range []struct{ devices, budget int }{{0, 0}, {1, -1}} {
		if _, err := NewRollout("1.1.0", c.budget, fleetOf(c.devices), rolloutStart); !errors.Is(err, ErrInvalidRollout) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}
