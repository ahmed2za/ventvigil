package domain

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func validReading() Reading {
	return Reading{
		Device: "vv-a1b2c3d4e5f6", Seq: 1, MeasuredAt: now,
		CO2: 650, PM25: 4.2, TemperatureC: 21.5, HumidityPct: 42,
		Health: Health{FirmwareVersion: "1.0.0", ResetReason: "poweron"},
	}
}

func TestReadingValidateAcceptsValid(t *testing.T) {
	if err := validReading().Validate(now); err != nil {
		t.Fatal(err)
	}
}

func TestReadingValidateRejects(t *testing.T) {
	cases := map[string]func(*Reading){
		"bad device id":     func(r *Reading) { r.Device = "sensor-1" },
		"zero seq":          func(r *Reading) { r.Seq = 0 },
		"seq over int64":    func(r *Reading) { r.Seq = math.MaxInt64 + 1 },
		"missing time":      func(r *Reading) { r.MeasuredAt = time.Time{} },
		"future time":       func(r *Reading) { r.MeasuredAt = now.Add(MaxClockSkew + time.Second) },
		"negative co2":      func(r *Reading) { r.CO2 = -1 },
		"co2 too high":      func(r *Reading) { r.CO2 = 40001 },
		"nan pm25":          func(r *Reading) { r.PM25 = math.NaN() },
		"too hot":           func(r *Reading) { r.TemperatureC = 61 },
		"humidity over 100": func(r *Reading) { r.HumidityPct = 100.5 },
		"long reset reason": func(r *Reading) { r.Health.ResetReason = strings.Repeat("x", 33) },
		"long fw version":   func(r *Reading) { r.Health.FirmwareVersion = strings.Repeat("1", 33) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			r := validReading()
			mutate(&r)
			err := r.Validate(now)
			if !errors.Is(err, ErrInvalidReading) && !errors.Is(err, ErrInvalidDeviceID) {
				t.Fatalf("want validation error, got %v", err)
			}
		})
	}
}

func TestReadingValidateAllowsSmallSkew(t *testing.T) {
	r := validReading()
	r.MeasuredAt = now.Add(MaxClockSkew)
	if err := r.Validate(now); err != nil {
		t.Fatal(err)
	}
}

func TestReadingValue(t *testing.T) {
	r := validReading()
	if r.Value(CO2) != 650 || r.Value(PM25) != 4.2 || r.Value(Temperature) != 21.5 ||
		r.Value(Humidity) != 42 || r.Value(Offline) != 0 {
		t.Fatal("Value returned the wrong field")
	}
}

func TestParseDeviceID(t *testing.T) {
	if _, err := ParseDeviceID("vv-000000000000"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "vv-ABCDEF000000", "vv-0000", "xx-000000000000", "vv-000000000000/#"} {
		if _, err := ParseDeviceID(bad); !errors.Is(err, ErrInvalidDeviceID) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDeviceIsOffline(t *testing.T) {
	interval := 30 * time.Second
	d := Device{LastSeen: now}
	if d.IsOffline(now.Add(90*time.Second), interval) {
		t.Fatal("offline at exactly 3 intervals")
	}
	if !d.IsOffline(now.Add(91*time.Second), interval) {
		t.Fatal("not offline after 3 intervals")
	}
	if (Device{}).IsOffline(now, interval) {
		t.Fatal("never-seen device reported offline")
	}
}
