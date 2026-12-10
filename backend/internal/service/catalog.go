package service

import (
	"context"
	"fmt"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// Catalog manages rooms and devices and answers the dashboard's read queries.
type Catalog struct {
	uow      domain.UnitOfWork
	interval time.Duration
	now      func() time.Time
}

func NewCatalog(uow domain.UnitOfWork, interval time.Duration, now func() time.Time) *Catalog {
	return &Catalog{uow: uow, interval: interval, now: now}
}

func (c *Catalog) CreateRoom(ctx context.Context, id, name string) (domain.Room, error) {
	r, err := domain.NewRoom(id, name)
	if err != nil {
		return r, err
	}
	return r, c.uow.Do(ctx, func(tx domain.Tx) error { return tx.Rooms().Create(ctx, r) })
}

// CreateDevice registers a device in a room. Provisioning (BLE + certificate)
// builds on this record.
func (c *Catalog) CreateDevice(ctx context.Context, id, roomID string) (domain.Device, error) {
	did, err := domain.ParseDeviceID(id)
	if err != nil {
		return domain.Device{}, err
	}
	d := domain.Device{ID: did, RoomID: roomID, State: domain.DeviceActive}
	return d, c.uow.Do(ctx, func(tx domain.Tx) error { return tx.Devices().Create(ctx, d) })
}

type DeviceView struct {
	Device  domain.Device
	Offline bool
	Latest  *domain.Reading // nil until the first reading
}

type Overview struct {
	Rooms   []domain.Room
	Devices []DeviceView
	Alerts  []domain.Alert
}

func (c *Catalog) Overview(ctx context.Context) (Overview, error) {
	var o Overview
	now := c.now()
	err := c.uow.Do(ctx, func(tx domain.Tx) error {
		rooms, err := tx.Rooms().List(ctx)
		if err != nil {
			return err
		}
		devices, err := tx.Devices().ListActive(ctx)
		if err != nil {
			return err
		}
		latest, err := tx.Readings().Latest(ctx)
		if err != nil {
			return err
		}
		alerts, err := tx.Alerts().ListOpen(ctx)
		if err != nil {
			return err
		}
		byDevice := make(map[domain.DeviceID]domain.Reading, len(latest))
		for _, r := range latest {
			byDevice[r.Device] = r
		}
		views := make([]DeviceView, 0, len(devices))
		for _, d := range devices {
			v := DeviceView{Device: d, Offline: d.IsOffline(now, c.interval)}
			if r, ok := byDevice[d.ID]; ok {
				v.Latest = &r
			}
			views = append(views, v)
		}
		o = Overview{Rooms: rooms, Devices: views, Alerts: alerts}
		return nil
	})
	return o, err
}

// MaxHistory bounds one history request.
const MaxHistory = 48 * time.Hour

func (c *Catalog) History(ctx context.Context, id string, from, to time.Time) ([]domain.Reading, error) {
	did, err := domain.ParseDeviceID(id)
	if err != nil {
		return nil, err
	}
	if !to.After(from) || to.Sub(from) > MaxHistory {
		return nil, fmt.Errorf("%w: need from < to and a span of at most %s", domain.ErrInvalidRange, MaxHistory)
	}
	var out []domain.Reading
	err = c.uow.Do(ctx, func(tx domain.Tx) error {
		if _, err := tx.Devices().Get(ctx, did); err != nil {
			return err
		}
		out, err = tx.Readings().Range(ctx, did, from, to)
		return err
	})
	return out, err
}
