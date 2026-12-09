package domain

import (
	"context"
	"time"
)

type RoomRepository interface {
	Create(ctx context.Context, r Room) error // ErrConflict if the id exists
	List(ctx context.Context) ([]Room, error)
}

type DeviceRepository interface {
	Create(ctx context.Context, d Device) error           // ErrConflict if the id exists, ErrNotFound if the room does not
	Get(ctx context.Context, id DeviceID) (Device, error) // ErrUnknownDevice if absent
	MarkSeen(ctx context.Context, id DeviceID, at time.Time, h Health) error
	List(ctx context.Context) ([]Device, error)
	ListActive(ctx context.Context) ([]Device, error)
}

type ReadingRepository interface {
	// Add stores r unless (device, seq) is already stored; it reports whether r was new.
	Add(ctx context.Context, r Reading, receivedAt time.Time) (bool, error)
	Latest(ctx context.Context) ([]Reading, error) // newest reading of each device
	Range(ctx context.Context, id DeviceID, from, to time.Time) ([]Reading, error)
}

type AlertRepository interface {
	Open(ctx context.Context, a Alert) (Alert, error)
	Clear(ctx context.Context, id DeviceID, m Metric, at time.Time) (Alert, error)
	ListOpen(ctx context.Context) ([]Alert, error)
}

type OwnerRepository interface {
	Create(ctx context.Context, email, passwordHash string) (Owner, error) // ErrConflict if the email exists
	ByEmail(ctx context.Context, email string) (Owner, error)              // ErrNotFound if absent
}

type SessionRepository interface {
	Create(ctx context.Context, s Session) error
	Get(ctx context.Context, id string) (Session, error) // ErrNotFound if absent
	Delete(ctx context.Context, id string) error
}

// Tx is the set of repositories bound to one transaction.
type Tx interface {
	Rooms() RoomRepository
	Devices() DeviceRepository
	Readings() ReadingRepository
	Alerts() AlertRepository
	Owners() OwnerRepository
	Sessions() SessionRepository
}

// UnitOfWork runs fn in one transaction: committed if fn returns nil, rolled back otherwise.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(Tx) error) error
}

// PasswordHasher hashes owner passwords with a slow, salted function.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) (bool, error)
}

// EventPublisher fans events out to live clients. It must not block.
type EventPublisher interface {
	Publish(e Event)
}

// Notifier tells the owner's phone about an alert change.
type Notifier interface {
	Notify(ctx context.Context, a Alert) error
}

type EventType string

const (
	EventReading      EventType = "reading"
	EventAlertOpened  EventType = "alert.opened"
	EventAlertCleared EventType = "alert.cleared"
)

type Event struct {
	Type    EventType
	Reading *Reading
	Alert   *Alert
}
