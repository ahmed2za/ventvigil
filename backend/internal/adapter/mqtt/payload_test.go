package mqtt

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const dev domain.DeviceID = "vv-a1b2c3d4e5f6"

const good = `{"seq":7,"measured_at_ms":1796731200000,"co2_ppm":812,"pm25_ugm3":4.5,
"temperature_c":21.3,"humidity_pct":44,"warming_up":false,
"health":{"fw_version":"1.0.0","uptime_s":120,"free_heap_bytes":150000,"rssi":-58,"reset_reason":"poweron","buffered":0}}`

func TestDecode(t *testing.T) {
	r, err := Decode(dev, []byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if r.Seq != 7 || r.CO2 != 812 || r.Health.RSSI != -58 || !r.MeasuredAt.Equal(time.UnixMilli(1796731200000)) {
		t.Fatalf("%+v", r)
	}
	back, err := Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	if r2, err := Decode(dev, back); err != nil || r2 != r {
		t.Fatalf("round trip: %+v %v", r2, err)
	}
}

func TestDecodeRejects(t *testing.T) {
	cases := map[string]string{
		"not json":      "{",
		"missing co2":   strings.Replace(good, `"co2_ppm":812,`, "", 1),
		"unknown field": strings.Replace(good, `"seq":7,`, `"seq":7,"cmd":"reboot",`, 1),
		"trailing":      good + "{}",
		"wrong type":    strings.Replace(good, `"co2_ppm":812`, `"co2_ppm":"812"`, 1),
		"negative seq":  strings.Replace(good, `"seq":7`, `"seq":-1`, 1),
		"too large":     good + strings.Repeat(" ", maxPayload),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(dev, []byte(body)); !errors.Is(err, errPayload) {
				t.Fatalf("accepted: %v", err)
			}
		})
	}
}

func TestDeviceFromTopic(t *testing.T) {
	if id, err := DeviceFromTopic("devices/vv-a1b2c3d4e5f6/readings"); err != nil || id != dev {
		t.Fatalf("%q %v", id, err)
	}
	for _, bad := range []string{"devices/x/readings", "devices/vv-a1b2c3d4e5f6/status", "a/b", "devices/vv-a1b2c3d4e5f6/readings/x"} {
		if _, err := DeviceFromTopic(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

type fakeIngest struct{ err error }

func (f fakeIngest) Handle(context.Context, domain.Reading) error { return f.err }

func TestOnMessageOutcomes(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	topic := "devices/" + string(dev) + "/readings"
	cases := []struct {
		topic, body string
		err         error
		want        string
	}{
		{topic, good, nil, "stored"},
		{"devices/bad/readings", good, nil, "invalid"},
		{topic, "{", nil, "invalid"},
		{topic, good, domain.ErrInvalidReading, "invalid"},
		{topic, good, domain.ErrUnknownDevice, "rejected"},
		{topic, good, domain.ErrDeviceRevoked, "rejected"},
		{topic, good, errors.New("db down"), "error"},
	}
	for _, c := range cases {
		results := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "r"}, []string{"result"})
		s := NewSubscriber(fakeIngest{c.err}, log, results)
		if got := s.OnMessage(context.Background(), c.topic, []byte(c.body)); got != c.want {
			t.Errorf("%s %v: got %s, want %s", c.topic, c.err, got, c.want)
		}
		if testutil.ToFloat64(results.WithLabelValues(c.want)) != 1 {
			t.Errorf("%s not counted", c.want)
		}
	}
}

// The text firmware/test/core_test.cpp expects the device to send.
func TestDecodeFirmwareMessage(t *testing.T) {
	r, err := Decode(dev, []byte(`{"seq":7,"measured_at_ms":1796731200000,"co2_ppm":812,"pm25_ugm3":4.5,"temperature_c":21.30,`+
		`"humidity_pct":44.0,"warming_up":false,"health":{"fw_version":"1.0.0","uptime_s":120,`+
		`"free_heap_bytes":150000,"rssi":-58,"reset_reason":"poweron","buffered":3}}`))
	if err != nil || r.Seq != 7 || r.CO2 != 812 || r.Health.Buffered != 3 {
		t.Fatalf("%+v %v", r, err)
	}
}
