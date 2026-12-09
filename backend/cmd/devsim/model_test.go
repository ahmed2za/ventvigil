package main

import (
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// A simulated week must stay physically valid and must sometimes cross the
// CO2 alert threshold, or the demo never shows an alert.
func TestModelStaysValidAndCrossesThreshold(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for seed := uint64(1); seed <= 5; seed++ {
		r := newRoom(seed)
		crossed := false
		for i := range 7 * 24 * 120 {
			at := start.Add(time.Duration(i) * 30 * time.Second)
			co2, pm25, temp, rh := r.step(30*time.Second, at)
			rd := domain.Reading{Device: "vv-000000000001", Seq: uint64(i + 1), MeasuredAt: at,
				CO2: co2, PM25: pm25, TemperatureC: temp, HumidityPct: rh}
			if err := rd.Validate(at); err != nil {
				t.Fatalf("seed %d step %d: %v", seed, i, err)
			}
			crossed = crossed || co2 > 1000
		}
		if !crossed {
			t.Errorf("seed %d never crossed 1000 ppm in a week", seed)
		}
	}
}
