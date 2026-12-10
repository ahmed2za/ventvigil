package httpapi

import (
	"encoding/json"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
	"github.com/ahmed2za/ventvigil/backend/internal/service"
)

// JSON shapes of the public API. Ratings are computed here so every client
// shows the same bands. Documented in docs/contracts/http.md.

type valueJSON struct {
	Value float64 `json:"value"`
	Level string  `json:"level"`
	Label string  `json:"label"`
}

type readingJSON struct {
	Device     domain.DeviceID             `json:"device"`
	Seq        uint64                      `json:"seq"`
	MeasuredAt time.Time                   `json:"measured_at"`
	WarmingUp  bool                        `json:"warming_up"`
	Values     map[domain.Metric]valueJSON `json:"values"`
}

func toReading(r domain.Reading) readingJSON {
	values := make(map[domain.Metric]valueJSON, 4)
	for _, m := range []domain.Metric{domain.CO2, domain.PM25, domain.Temperature, domain.Humidity} {
		v := r.Value(m)
		rating := domain.Rate(m, v)
		values[m] = valueJSON{Value: v, Level: rating.Level.String(), Label: rating.Label}
	}
	return readingJSON{Device: r.Device, Seq: r.Seq, MeasuredAt: r.MeasuredAt, WarmingUp: r.WarmingUp, Values: values}
}

type alertJSON struct {
	ID        int64           `json:"id"`
	Device    domain.DeviceID `json:"device"`
	Metric    domain.Metric   `json:"metric"`
	Value     float64         `json:"value"`
	OpenedAt  time.Time       `json:"opened_at"`
	ClearedAt *time.Time      `json:"cleared_at"`
}

func toAlert(a domain.Alert) alertJSON {
	out := alertJSON{ID: a.ID, Device: a.Device, Metric: a.Metric, Value: a.Value, OpenedAt: a.OpenedAt}
	if !a.IsOpen() {
		out.ClearedAt = &a.ClearedAt
	}
	return out
}

type roomJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type healthJSON struct {
	FirmwareVersion string `json:"fw_version"`
	UptimeS         uint32 `json:"uptime_s"`
	FreeHeapBytes   uint32 `json:"free_heap_bytes"`
	RSSI            int    `json:"rssi"`
	ResetReason     string `json:"reset_reason"`
	Buffered        uint32 `json:"buffered"`
}

type deviceJSON struct {
	ID       domain.DeviceID `json:"id"`
	Room     string          `json:"room"`
	State    string          `json:"state"`
	Offline  bool            `json:"offline"`
	LastSeen *time.Time      `json:"last_seen"`
	Health   healthJSON      `json:"health"`
	Latest   *readingJSON    `json:"latest"`
}

type overviewJSON struct {
	Rooms   []roomJSON   `json:"rooms"`
	Devices []deviceJSON `json:"devices"`
	Alerts  []alertJSON  `json:"alerts"`
}

func toOverview(o service.Overview) overviewJSON {
	out := overviewJSON{Rooms: []roomJSON{}, Devices: []deviceJSON{}, Alerts: []alertJSON{}}
	for _, r := range o.Rooms {
		out.Rooms = append(out.Rooms, roomJSON(r))
	}
	for _, v := range o.Devices {
		d := deviceJSON{ID: v.Device.ID, Room: v.Device.RoomID, State: string(v.Device.State), Offline: v.Offline,
			Health: healthJSON(v.Device.Health)}
		if !v.Device.LastSeen.IsZero() {
			d.LastSeen = &v.Device.LastSeen
		}
		if v.Latest != nil {
			r := toReading(*v.Latest)
			d.Latest = &r
		}
		out.Devices = append(out.Devices, d)
	}
	for _, a := range o.Alerts {
		out.Alerts = append(out.Alerts, toAlert(a))
	}
	return out
}

type eventJSON struct {
	Type    domain.EventType `json:"type"`
	Reading *readingJSON     `json:"reading,omitempty"`
	Alert   *alertJSON       `json:"alert,omitempty"`
}

// EncodeEvent is the JSON of a live event. Push messages carry the same one.
func EncodeEvent(e domain.Event) ([]byte, error) { return json.Marshal(toEvent(e)) }

func toEvent(e domain.Event) eventJSON {
	out := eventJSON{Type: e.Type}
	if e.Reading != nil {
		r := toReading(*e.Reading)
		out.Reading = &r
	}
	if e.Alert != nil {
		a := toAlert(*e.Alert)
		out.Alert = &a
	}
	return out
}
