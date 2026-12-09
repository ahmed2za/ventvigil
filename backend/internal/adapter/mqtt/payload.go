// Package mqtt receives device readings from the broker.
package mqtt

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// ReadingsTopic is the subscription filter; the broker ACL lets each device
// publish only to devices/<its certificate CN>/readings.
const ReadingsTopic = "devices/+/readings"

const maxPayload = 1024

// payload is the wire format documented in docs/contracts/mqtt.md. Pointers
// make a missing field an error instead of a silent zero.
type payload struct {
	Seq          *uint64  `json:"seq"`
	MeasuredAtMs *int64   `json:"measured_at_ms"`
	CO2          *float64 `json:"co2_ppm"`
	PM25         *float64 `json:"pm25_ugm3"`
	Temperature  *float64 `json:"temperature_c"`
	Humidity     *float64 `json:"humidity_pct"`
	WarmingUp    bool     `json:"warming_up"`
	Health       struct {
		FirmwareVersion string `json:"fw_version"`
		UptimeS         uint32 `json:"uptime_s"`
		FreeHeapBytes   uint32 `json:"free_heap_bytes"`
		RSSI            int    `json:"rssi"`
		ResetReason     string `json:"reset_reason"`
		Buffered        uint32 `json:"buffered"`
	} `json:"health"`
}

var errPayload = errors.New("bad payload")

// DeviceFromTopic extracts the device ID from devices/<id>/readings.
func DeviceFromTopic(topic string) (domain.DeviceID, error) {
	parts := strings.Split(topic, "/")
	if len(parts) != 3 || parts[0] != "devices" || parts[2] != "readings" {
		return "", fmt.Errorf("%w: topic %q", errPayload, topic)
	}
	return domain.ParseDeviceID(parts[1])
}

// Decode parses a payload strictly. Range checks happen in domain.Reading.Validate.
func Decode(id domain.DeviceID, b []byte) (domain.Reading, error) {
	if len(b) > maxPayload {
		return domain.Reading{}, fmt.Errorf("%w: %d bytes exceeds %d", errPayload, len(b), maxPayload)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var p payload
	if err := dec.Decode(&p); err != nil {
		return domain.Reading{}, fmt.Errorf("%w: %v", errPayload, err)
	}
	if dec.More() {
		return domain.Reading{}, fmt.Errorf("%w: trailing data", errPayload)
	}
	if p.Seq == nil || p.MeasuredAtMs == nil || p.CO2 == nil || p.PM25 == nil || p.Temperature == nil || p.Humidity == nil {
		return domain.Reading{}, fmt.Errorf("%w: missing required field", errPayload)
	}
	return domain.Reading{
		Device: id, Seq: *p.Seq, MeasuredAt: time.UnixMilli(*p.MeasuredAtMs).UTC(),
		CO2: *p.CO2, PM25: *p.PM25, TemperatureC: *p.Temperature, HumidityPct: *p.Humidity,
		WarmingUp: p.WarmingUp,
		Health: domain.Health{
			FirmwareVersion: p.Health.FirmwareVersion, UptimeS: p.Health.UptimeS,
			FreeHeapBytes: p.Health.FreeHeapBytes, RSSI: p.Health.RSSI,
			ResetReason: p.Health.ResetReason, Buffered: p.Health.Buffered,
		},
	}, nil
}

// Encode is the inverse of Decode, used by the device simulator.
func Encode(r domain.Reading) ([]byte, error) {
	seq, ms := r.Seq, r.MeasuredAt.UnixMilli()
	p := payload{Seq: &seq, MeasuredAtMs: &ms, CO2: &r.CO2, PM25: &r.PM25,
		Temperature: &r.TemperatureC, Humidity: &r.HumidityPct, WarmingUp: r.WarmingUp}
	p.Health.FirmwareVersion, p.Health.UptimeS, p.Health.FreeHeapBytes = r.Health.FirmwareVersion, r.Health.UptimeS, r.Health.FreeHeapBytes
	p.Health.RSSI, p.Health.ResetReason, p.Health.Buffered = r.Health.RSSI, r.Health.ResetReason, r.Health.Buffered
	return json.Marshal(p)
}
