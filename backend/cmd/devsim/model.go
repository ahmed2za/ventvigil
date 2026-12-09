package main

import (
	"math"
	"math/rand/v2"
	"time"
)

// room is a toy single-zone air model: occupants add CO2, ventilation pulls
// it back to outdoor level, cooking adds particles that settle out.
type room struct {
	co2, pm25  float64
	occupants  int
	windowOpen bool
	phase      float64 // offsets the daily temperature curve per room
	rng        *rand.Rand
}

const (
	outdoorCO2   = 420.0
	perPersonPPM = 18.0 // ppm per minute per occupant in a small closed room
	closedACH    = 0.3  // air changes per hour with the window shut
	openACH      = 4.0
	settlePerMin = 0.08
)

func newRoom(seed uint64) *room {
	rng := rand.New(rand.NewPCG(seed, seed*7919+1))
	return &room{co2: 450 + rng.Float64()*100, pm25: 3 + rng.Float64()*3, phase: rng.Float64() * 2 * math.Pi, rng: rng}
}

// step advances the model by dt and returns the four measurements.
func (r *room) step(dt time.Duration, at time.Time) (co2, pm25, tempC, rh float64) {
	min := dt.Minutes()
	// Occupancy and window changes are rare events.
	if r.rng.Float64() < 0.02*min {
		r.occupants = r.rng.IntN(4)
	}
	if r.rng.Float64() < 0.01*min {
		r.windowOpen = !r.windowOpen
	}
	if r.rng.Float64() < 0.003*min {
		r.pm25 += 20 + r.rng.Float64()*60 // cooking or a candle
	}
	ach := closedACH
	if r.windowOpen {
		ach = openACH
	}
	r.co2 += float64(r.occupants)*perPersonPPM*min - (r.co2-outdoorCO2)*(ach/60)*min
	r.pm25 -= (r.pm25 - 4) * settlePerMin * min
	day := 2 * math.Pi * float64(at.Hour()*60+at.Minute()) / (24 * 60)
	tempC = 21.5 + 1.5*math.Sin(day+r.phase) + r.rng.NormFloat64()*0.1
	rh = 45 + 8*math.Sin(day+r.phase+1) + r.rng.NormFloat64()*0.5
	co2 = clamp(r.co2+r.rng.NormFloat64()*8, 400, 5000)
	pm25 = clamp(r.pm25+r.rng.NormFloat64()*0.5, 0, 500)
	return co2, pm25, tempC, clamp(rh, 0, 100)
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
