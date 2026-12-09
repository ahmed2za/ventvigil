package domain

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

var co2 = Thresholds{Raise: 1000, Clear: 900, Hold: 2 * time.Minute}

// feed observes values 30 s apart starting at now and returns the transitions.
func feed(s Tracker, th Thresholds, values ...float64) (Tracker, []Transition) {
	var out []Transition
	for i, v := range values {
		var tr Transition
		s, tr = s.Observe(v, now.Add(time.Duration(i)*30*time.Second), th)
		out = append(out, tr)
	}
	return s, out
}

func count(trs []Transition, want Transition) int {
	n := 0
	for _, t := range trs {
		if t == want {
			n++
		}
	}
	return n
}

func TestTrackerRaisesAfterHold(t *testing.T) {
	// 5 readings 30 s apart span exactly 2 minutes.
	s, trs := feed(Tracker{}, co2, 1100, 1100, 1100, 1100, 1100)
	if !s.Open || trs[4] != Raised || count(trs, Raised) != 1 {
		t.Fatalf("got %v open=%v", trs, s.Open)
	}
}

func TestTrackerIgnoresShortSpike(t *testing.T) {
	s, trs := feed(Tracker{}, co2, 1100, 1100, 1100, 800, 1100, 1100)
	if s.Open || count(trs, Raised) != 0 {
		t.Fatalf("spike raised: %v", trs)
	}
}

func TestTrackerClearsAtOrBelowClear(t *testing.T) {
	s, _ := feed(Tracker{}, co2, 1100, 1100, 1100, 1100, 1100)
	var tr Transition
	base := now.Add(10 * time.Minute)
	for i := range 5 {
		s, tr = s.Observe(900, base.Add(time.Duration(i)*30*time.Second), co2)
	}
	if s.Open || tr != Cleared {
		t.Fatalf("not cleared: open=%v tr=%v", s.Open, tr)
	}
}

func TestTrackerIgnoresStaleReadings(t *testing.T) {
	s, _ := Tracker{}.Observe(1100, now, co2)
	s2, tr := s.Observe(1100, now.Add(-time.Minute), co2)
	if tr != NoChange || s2 != s {
		t.Fatal("stale reading changed state")
	}
}

func TestTrackerZeroHoldRaisesImmediately(t *testing.T) {
	_, tr := Tracker{}.Observe(1001, now, Thresholds{Raise: 1000, Clear: 900})
	if tr != Raised {
		t.Fatal("zero hold did not raise")
	}
}

// Once open, a value hovering between Clear and Raise never flaps.
func TestTrackerHoveringNeverFlaps(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	s, _ := feed(Tracker{}, co2, 1100, 1100, 1100, 1100, 1100)
	values := make([]float64, 1000)
	for i := range values {
		values[i] = 900.01 + rng.Float64()*199.98
	}
	var trs []Transition
	start := now.Add(time.Hour)
	for i, v := range values {
		var tr Transition
		s, tr = s.Observe(v, start.Add(time.Duration(i)*30*time.Second), co2)
		trs = append(trs, tr)
	}
	if !s.Open || count(trs, Raised)+count(trs, Cleared) != 0 {
		t.Fatalf("flapped: raised=%d cleared=%d", count(trs, Raised), count(trs, Cleared))
	}
}

func TestThresholdsValidate(t *testing.T) {
	if err := co2.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, th := range DefaultThresholds() {
		if err := th.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	bad := []Thresholds{
		{Raise: 900, Clear: 900},
		{Raise: 900, Clear: 1000},
		{Raise: 1000, Clear: -1},
		{Raise: math.NaN(), Clear: 1},
		{Raise: math.Inf(1), Clear: 1},
		{Raise: 1000, Clear: 900, Hold: -time.Second},
		{Raise: 1000, Clear: 900, Hold: 2 * time.Hour},
	}
	for _, th := range bad {
		if err := th.Validate(); !errors.Is(err, ErrInvalidThreshold) {
			t.Errorf("%+v accepted", th)
		}
	}
}

func TestAlertIsOpen(t *testing.T) {
	a := Alert{OpenedAt: now}
	if !a.IsOpen() {
		t.Fatal("new alert not open")
	}
	a.ClearedAt = now
	if a.IsOpen() {
		t.Fatal("cleared alert open")
	}
}
