package domain

import (
	"fmt"
	"math"
	"time"
)

// Health is the device's self-report sent with every reading.
type Health struct {
	FirmwareVersion string
	UptimeS         uint32
	FreeHeapBytes   uint32
	RSSI            int
	ResetReason     string
	Buffered        uint32
}

type Reading struct {
	Device       DeviceID
	Seq          uint64 // per-device, persisted on the device; dedupes QoS 1 redelivery
	MeasuredAt   time.Time
	CO2          float64 // ppm
	PM25         float64 // µg/m³
	TemperatureC float64
	HumidityPct  float64
	WarmingUp    bool
	Health       Health
}

// MaxClockSkew is how far in the future a device timestamp may be.
const MaxClockSkew = 60 * time.Second

const maxLabelLen = 32

// Validate rejects anything a sensor cannot physically report. NaN fails every
// range check, so it is rejected too.
func (r Reading) Validate(now time.Time) error {
	if _, err := ParseDeviceID(string(r.Device)); err != nil {
		return err
	}
	if r.Seq == 0 || r.Seq > math.MaxInt64 {
		return fmt.Errorf("%w: seq must be in [1, 2^63)", ErrInvalidReading)
	}
	if r.MeasuredAt.IsZero() || r.MeasuredAt.After(now.Add(MaxClockSkew)) {
		return fmt.Errorf("%w: measured_at %s is missing or in the future", ErrInvalidReading, r.MeasuredAt)
	}
	for _, c := range []struct {
		m      Metric
		lo, hi float64
	}{
		{CO2, 0, 40000}, // SCD41 output range
		{PM25, 0, 1000}, // SPS30 output range
		{Temperature, -10, 60},
		{Humidity, 0, 100},
	} {
		if v := r.Value(c.m); !(v >= c.lo && v <= c.hi) {
			return fmt.Errorf("%w: %s %v outside [%v, %v]", ErrInvalidReading, c.m, v, c.lo, c.hi)
		}
	}
	if len(r.Health.FirmwareVersion) > maxLabelLen || len(r.Health.ResetReason) > maxLabelLen {
		return fmt.Errorf("%w: health label longer than %d bytes", ErrInvalidReading, maxLabelLen)
	}
	return nil
}

func (r Reading) Value(m Metric) float64 {
	switch m {
	case CO2:
		return r.CO2
	case PM25:
		return r.PM25
	case Temperature:
		return r.TemperatureC
	case Humidity:
		return r.HumidityPct
	}
	return 0
}
