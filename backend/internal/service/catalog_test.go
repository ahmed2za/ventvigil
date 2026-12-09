package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

func newCatalog(t *testing.T) (*Catalog, *memStore, *time.Time) {
	t.Helper()
	clock := t0
	store := newStore()
	return NewCatalog(store, 30*time.Second, func() time.Time { return clock }), store, &clock
}

func TestCreateRoomAndDevice(t *testing.T) {
	c, store, _ := newCatalog(t)
	ctx := context.Background()
	if _, err := c.CreateRoom(ctx, "bedroom", "Bedroom"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateRoom(ctx, "bedroom", "Again"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate room: %v", err)
	}
	if _, err := c.CreateRoom(ctx, "Bad Id", "x"); !errors.Is(err, domain.ErrInvalidRoom) {
		t.Fatalf("bad room: %v", err)
	}
	d, err := c.CreateDevice(ctx, string(dev), "bedroom")
	if err != nil || d.State != domain.DeviceActive || store.devices[dev].RoomID != "bedroom" {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := c.CreateDevice(ctx, "vv-000000000000", "attic"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown room: %v", err)
	}
	if _, err := c.CreateDevice(ctx, "nope", "bedroom"); !errors.Is(err, domain.ErrInvalidDeviceID) {
		t.Fatalf("bad id: %v", err)
	}
}

func TestOverview(t *testing.T) {
	c, store, clock := newCatalog(t)
	ctx := context.Background()
	store.rooms = []domain.Room{{ID: "bedroom", Name: "Bedroom"}}
	store.devices[dev] = domain.Device{ID: dev, RoomID: "bedroom", State: domain.DeviceActive, LastSeen: t0}
	store.devices["vv-000000000000"] = domain.Device{ID: "vv-000000000000", RoomID: "bedroom", State: domain.DeviceActive}
	store.readings[dev] = map[uint64]domain.Reading{
		1: {Device: dev, Seq: 1, MeasuredAt: t0.Add(-time.Minute), CO2: 500},
		2: {Device: dev, Seq: 2, MeasuredAt: t0, CO2: 900},
	}
	store.alerts = []domain.Alert{{ID: 1, Device: dev, Metric: domain.CO2, OpenedAt: t0}}

	*clock = t0.Add(2 * time.Minute)
	o, err := c.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Rooms) != 1 || len(o.Devices) != 2 || len(o.Alerts) != 1 {
		t.Fatalf("%+v", o)
	}
	never, seen := o.Devices[0], o.Devices[1]
	if never.Latest != nil || never.Offline {
		t.Errorf("never-seen device: %+v", never)
	}
	if seen.Latest == nil || seen.Latest.CO2 != 900 || !seen.Offline {
		t.Errorf("seen device: %+v", seen)
	}
	for _, method := range []string{"ListRooms", "ListDevices", "Latest", "ListOpen"} {
		store.failOn = method
		if _, err := c.Overview(ctx); !errors.Is(err, errBoom) {
			t.Errorf("%s: %v", method, err)
		}
	}
}

func TestHistory(t *testing.T) {
	c, store, _ := newCatalog(t)
	ctx := context.Background()
	store.devices[dev] = domain.Device{ID: dev, State: domain.DeviceActive}
	store.readings[dev] = map[uint64]domain.Reading{
		1: {Device: dev, Seq: 1, MeasuredAt: t0},
		2: {Device: dev, Seq: 2, MeasuredAt: t0.Add(time.Hour)},
	}
	got, err := c.History(ctx, string(dev), t0, t0.Add(30*time.Minute))
	if err != nil || len(got) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := c.History(ctx, string(dev), t0, t0); !errors.Is(err, domain.ErrInvalidRange) {
		t.Errorf("empty range: %v", err)
	}
	if _, err := c.History(ctx, string(dev), t0, t0.Add(MaxHistory+time.Second)); !errors.Is(err, domain.ErrInvalidRange) {
		t.Errorf("long range: %v", err)
	}
	if _, err := c.History(ctx, "bad", t0, t0.Add(time.Hour)); !errors.Is(err, domain.ErrInvalidDeviceID) {
		t.Errorf("bad id: %v", err)
	}
	if _, err := c.History(ctx, "vv-ffffffffffff", t0, t0.Add(time.Hour)); !errors.Is(err, domain.ErrUnknownDevice) {
		t.Errorf("unknown: %v", err)
	}
}
