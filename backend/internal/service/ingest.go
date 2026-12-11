// Package service holds VentVigil's use cases. It depends on domain ports only.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

type trackerKey struct {
	device domain.DeviceID
	metric domain.Metric
}

// Ingest validates and stores readings, and opens and clears alerts.
type Ingest struct {
	uow        domain.UnitOfWork
	events     domain.EventPublisher
	notifier   domain.Notifier
	thresholds map[domain.Metric]domain.Thresholds
	interval   time.Duration
	now        func() time.Time
	log        *slog.Logger

	// shortcut: one lock serialises all ingest, which keeps per-device order
	// trivially correct; shard it by device if ingest ever becomes the bottleneck.
	mu       sync.Mutex
	trackers map[trackerKey]domain.Tracker
}

func NewIngest(uow domain.UnitOfWork, events domain.EventPublisher, notifier domain.Notifier,
	thresholds map[domain.Metric]domain.Thresholds, interval time.Duration,
	now func() time.Time, log *slog.Logger,
) *Ingest {
	return &Ingest{
		uow: uow, events: events, notifier: notifier, thresholds: thresholds,
		interval: interval, now: now, log: log, trackers: map[trackerKey]domain.Tracker{},
	}
}

// Restore marks alerts that were open before a restart as open again, so they
// can clear instead of being raised a second time.
func (s *Ingest) Restore(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.uow.Do(ctx, func(tx domain.Tx) error {
		open, err := tx.Alerts().ListOpen(ctx)
		for _, a := range open {
			s.trackers[trackerKey{a.Device, a.Metric}] = domain.Tracker{Open: true}
		}
		return err
	})
}

// Handle stores one reading. Duplicates are accepted and ignored.
func (s *Ingest) Handle(ctx context.Context, r domain.Reading) error {
	now := s.now()
	if err := r.Validate(now); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	next := map[trackerKey]domain.Tracker{}
	var changed []domain.Event
	fresh := false
	err := s.uow.Do(ctx, func(tx domain.Tx) error {
		next, changed = map[trackerKey]domain.Tracker{}, nil // the UoW may retry fn
		d, err := tx.Devices().Get(ctx, r.Device)
		if err != nil {
			return err
		}
		if d.State != domain.DeviceActive {
			return domain.ErrDeviceRevoked
		}
		if fresh, err = tx.Readings().Add(ctx, r, now); err != nil || !fresh {
			return err
		}
		if err := tx.Devices().MarkSeen(ctx, r.Device, now, r.Health); err != nil {
			return err
		}
		if err := observeVersion(ctx, tx, r.Device, r.Health.FirmwareVersion, now); err != nil {
			return err
		}
		offline := trackerKey{r.Device, domain.Offline}
		if s.trackers[offline].Open {
			a, err := tx.Alerts().Clear(ctx, r.Device, domain.Offline, now)
			if err != nil {
				return err
			}
			next[offline] = domain.Tracker{}
			changed = append(changed, domain.Event{Type: domain.EventAlertCleared, Alert: &a})
		}
		if r.WarmingUp {
			return nil
		}
		for _, m := range domain.AlertMetrics {
			key := trackerKey{r.Device, m}
			t, tr := s.trackers[key].Observe(r.Value(m), r.MeasuredAt, s.thresholds[m])
			next[key] = t
			ev, err := s.apply(ctx, tx, tr, domain.Alert{Device: r.Device, Metric: m, Value: r.Value(m), OpenedAt: r.MeasuredAt}, r.MeasuredAt)
			if err != nil {
				return err
			}
			if ev != nil {
				changed = append(changed, *ev)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("ingest %s seq %d: %w", r.Device, r.Seq, err)
	}
	if !fresh {
		s.log.Debug("duplicate reading ignored", "device", r.Device, "seq", r.Seq)
		return nil
	}
	for k, t := range next {
		s.trackers[k] = t
	}
	s.events.Publish(domain.Event{Type: domain.EventReading, Reading: &r})
	s.emit(ctx, changed)
	return nil
}

// CheckOffline opens a device-offline alert for every active device that has
// missed OfflineAfter publish intervals. Run it on a ticker.
func (s *Ingest) CheckOffline(ctx context.Context) error {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	var opened []trackerKey
	var changed []domain.Event
	err := s.uow.Do(ctx, func(tx domain.Tx) error {
		opened, changed = nil, nil
		devices, err := tx.Devices().ListActive(ctx)
		if err != nil {
			return err
		}
		for _, d := range devices {
			key := trackerKey{d.ID, domain.Offline}
			if s.trackers[key].Open || !d.IsOffline(now, s.interval) {
				continue
			}
			a, err := tx.Alerts().Open(ctx, domain.Alert{Device: d.ID, Metric: domain.Offline, OpenedAt: now})
			if err != nil {
				return err
			}
			opened = append(opened, key)
			changed = append(changed, domain.Event{Type: domain.EventAlertOpened, Alert: &a})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("check offline: %w", err)
	}
	for _, k := range opened {
		s.trackers[k] = domain.Tracker{Open: true}
	}
	s.emit(ctx, changed)
	return nil
}

// Revoke stops a device's readings and clears its alerts, which nothing else
// would do once it is silent.
func (s *Ingest) Revoke(ctx context.Context, id domain.DeviceID) error {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []domain.Event
	err := s.uow.Do(ctx, func(tx domain.Tx) error {
		changed = nil
		if err := tx.Devices().Revoke(ctx, id); err != nil {
			return err
		}
		if err := tx.Enrolments().Cancel(ctx, id); err != nil {
			return err
		}
		if err := dropFromRollout(ctx, tx, id); err != nil {
			return err
		}
		open, err := tx.Alerts().ListOpen(ctx)
		if err != nil {
			return err
		}
		for _, a := range open {
			if a.Device != id {
				continue
			}
			cleared, err := tx.Alerts().Clear(ctx, id, a.Metric, now)
			if err != nil {
				return err
			}
			changed = append(changed, domain.Event{Type: domain.EventAlertCleared, Alert: &cleared})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("revoke %s: %w", id, err)
	}
	s.emit(ctx, changed)
	return nil
}

func (s *Ingest) apply(ctx context.Context, tx domain.Tx, tr domain.Transition, a domain.Alert, at time.Time) (*domain.Event, error) {
	switch tr {
	case domain.Raised:
		opened, err := tx.Alerts().Open(ctx, a)
		return &domain.Event{Type: domain.EventAlertOpened, Alert: &opened}, err
	case domain.Cleared:
		cleared, err := tx.Alerts().Clear(ctx, a.Device, a.Metric, at)
		return &domain.Event{Type: domain.EventAlertCleared, Alert: &cleared}, err
	}
	return nil, nil
}

// emit runs after commit. A failed push must not undo a stored reading, so
// notifier errors are logged, not returned.
func (s *Ingest) emit(ctx context.Context, events []domain.Event) {
	for _, e := range events {
		s.events.Publish(e)
		if err := s.notifier.Notify(ctx, e); err != nil && !errors.Is(err, context.Canceled) {
			s.log.Warn("push notification failed", "device", e.Alert.Device, "metric", e.Alert.Metric, "err", err)
		}
	}
}
