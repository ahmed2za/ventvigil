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
	Revoke(ctx context.Context, id DeviceID) error // ErrUnknownDevice if absent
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

// PushTokenRepository holds the phones that get alerts, one per session.
type PushTokenRepository interface {
	Set(ctx context.Context, sessionID, token string) error // ErrNotFound if the session is gone
	ListActive(ctx context.Context, now time.Time) ([]string, error)
	Delete(ctx context.Context, token string) error
}

// EnrolmentRepository holds one-time codes, as SHA-256, at most one per device,
// and the certificates they were traded for.
type EnrolmentRepository interface {
	Set(ctx context.Context, id DeviceID, codeHash []byte, expires time.Time) error
	Take(ctx context.Context, id DeviceID, codeHash []byte, now time.Time) error // ErrUnauthorized unless it is there and in time
	Cancel(ctx context.Context, id DeviceID) error
	AddCertificate(ctx context.Context, id DeviceID, serial string, expires time.Time) error
	Revoked(ctx context.Context, now time.Time) ([]string, error) // serials of revoked devices' unexpired certificates
}

// CertificateIssuer signs certificate requests (PEM) and tells the broker which
// certificates to turn away.
type CertificateIssuer interface {
	Issue(id DeviceID, csr []byte) (Certificate, error) // ErrInvalidCSR
	PublishRevoked(serials []string) error
}

type ReleaseRepository interface {
	Add(ctx context.Context, r Release, image []byte) error // ErrConflict if the version exists
	List(ctx context.Context) ([]Release, error)
	Image(ctx context.Context, sha256 string) ([]byte, error) // ErrNotFound if absent
}

type RolloutRepository interface {
	Latest(ctx context.Context) (Rollout, error) // ErrNotFound if there was none
	Save(ctx context.Context, r *Rollout) error  // sets the id of a new one
}

// ImageVerifier checks a firmware image's signature and reads its version.
type ImageVerifier interface {
	Verify(image []byte) (version string, err error) // ErrInvalidImage
}

// Tx is the set of repositories bound to one transaction.
type Tx interface {
	Rooms() RoomRepository
	Devices() DeviceRepository
	Readings() ReadingRepository
	Alerts() AlertRepository
	Owners() OwnerRepository
	Sessions() SessionRepository
	PushTokens() PushTokenRepository
	Enrolments() EnrolmentRepository
	Releases() ReleaseRepository
	Rollouts() RolloutRepository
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
	Notify(ctx context.Context, e Event) error
}

// PushSender delivers one alert event to one phone.
type PushSender interface {
	Send(ctx context.Context, token string, e Event) error // ErrPushTokenGone if the app was removed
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
