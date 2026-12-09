package domain

import (
	"fmt"
	"math"
	"time"
)

// AlertMetrics are the metrics that raise alerts. Temperature and humidity are
// rated for comfort but never alert.
var AlertMetrics = [...]Metric{CO2, PM25}

// Thresholds give an alert hysteresis: it raises above Raise and clears at or
// below Clear, and either change must hold for Hold before it counts.
type Thresholds struct {
	Raise float64
	Clear float64
	Hold  time.Duration
}

const maxHold = time.Hour

func (t Thresholds) Validate() error {
	finite := !math.IsNaN(t.Raise) && !math.IsInf(t.Raise, 0) && !math.IsNaN(t.Clear) && !math.IsInf(t.Clear, 0)
	if !finite || t.Clear < 0 || t.Clear >= t.Raise || t.Hold < 0 || t.Hold > maxHold {
		return fmt.Errorf("%w: need 0 <= clear < raise and 0 <= hold <= %s", ErrInvalidThreshold, maxHold)
	}
	return nil
}

func DefaultThresholds() map[Metric]Thresholds {
	return map[Metric]Thresholds{
		CO2:  {Raise: 1000, Clear: 900, Hold: 2 * time.Minute},
		PM25: {Raise: 35.4, Clear: 25, Hold: 5 * time.Minute},
	}
}

type Transition int

const (
	NoChange Transition = iota
	Raised
	Cleared
)

// Tracker is the hysteresis state of one (device, metric) pair. It is a value:
// Observe returns the next state instead of mutating, so a caller can discard
// it if the surrounding transaction fails.
type Tracker struct {
	Open  bool
	since time.Time // when the value first crossed toward the other state
	last  time.Time // newest reading seen; older ones are ignored
}

func (s Tracker) Observe(v float64, at time.Time, th Thresholds) (Tracker, Transition) {
	if !s.last.IsZero() && !at.After(s.last) {
		return s, NoChange
	}
	s.last = at
	crossing := v > th.Raise
	if s.Open {
		crossing = v <= th.Clear
	}
	if !crossing {
		s.since = time.Time{}
		return s, NoChange
	}
	if s.since.IsZero() {
		s.since = at
	}
	if at.Sub(s.since) < th.Hold {
		return s, NoChange
	}
	s.since = time.Time{}
	s.Open = !s.Open
	if s.Open {
		return s, Raised
	}
	return s, Cleared
}

type Alert struct {
	ID        int64
	Device    DeviceID
	Metric    Metric
	Value     float64 // the reading that opened it; 0 for Offline
	OpenedAt  time.Time
	ClearedAt time.Time // zero while open
}

func (a Alert) IsOpen() bool { return a.ClearedAt.IsZero() }
