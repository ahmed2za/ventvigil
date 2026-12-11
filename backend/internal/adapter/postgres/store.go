// Package postgres implements the domain repositories and unit of work on PostgreSQL.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// Store is the unit of work. Each Do call is one transaction.
type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Do(ctx context.Context, fn func(domain.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(repos{tx}) })
}

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

type repos struct{ tx pgx.Tx }

func (r repos) Rooms() domain.RoomRepository           { return rooms(r) }
func (r repos) Owners() domain.OwnerRepository         { return owners(r) }
func (r repos) Sessions() domain.SessionRepository     { return sessions(r) }
func (r repos) PushTokens() domain.PushTokenRepository { return pushTokens(r) }
func (r repos) Enrolments() domain.EnrolmentRepository { return enrolments(r) }
func (r repos) Devices() domain.DeviceRepository       { return devices(r) }
func (r repos) Readings() domain.ReadingRepository     { return readings(r) }
func (r repos) Releases() domain.ReleaseRepository     { return releases(r) }
func (r repos) Rollouts() domain.RolloutRepository     { return rollouts(r) }
func (r repos) Alerts() domain.AlertRepository         { return alerts(r) }

// mapErr turns constraint violations into domain errors.
func mapErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505": // unique_violation
			return fmt.Errorf("%w: %s", domain.ErrConflict, pg.ConstraintName)
		case "23503": // foreign_key_violation
			return fmt.Errorf("%w: %s", domain.ErrNotFound, pg.ConstraintName)
		}
	}
	return err
}

type rooms repos

func (r rooms) Create(ctx context.Context, room domain.Room) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO rooms (id, name) VALUES ($1, $2)`, room.ID, room.Name)
	return mapErr(err)
}

func (r rooms) List(ctx context.Context) ([]domain.Room, error) {
	rows, err := r.tx.Query(ctx, `SELECT id, name FROM rooms ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Room])
}

type owners repos

func (r owners) Create(ctx context.Context, email, hash string) (domain.Owner, error) {
	o := domain.Owner{Email: email, PasswordHash: hash}
	err := r.tx.QueryRow(ctx, `INSERT INTO owners (email, password_hash) VALUES ($1, $2) RETURNING id`, email, hash).Scan(&o.ID)
	return o, mapErr(err)
}

func (r owners) ByEmail(ctx context.Context, email string) (domain.Owner, error) {
	var o domain.Owner
	err := r.tx.QueryRow(ctx, `SELECT id, email, password_hash FROM owners WHERE email = $1`, email).Scan(&o.ID, &o.Email, &o.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, domain.ErrNotFound
	}
	return o, err
}

type sessions repos

func (r sessions) Create(ctx context.Context, s domain.Session) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO sessions (id, secret_hash, owner_id, expires_at) VALUES ($1, $2, $3, $4)`,
		s.ID, s.SecretHash, s.OwnerID, s.ExpiresAt)
	return mapErr(err)
}

func (r sessions) Get(ctx context.Context, id string) (domain.Session, error) {
	s := domain.Session{ID: id}
	err := r.tx.QueryRow(ctx, `SELECT secret_hash, owner_id, expires_at FROM sessions WHERE id = $1`, id).
		Scan(&s.SecretHash, &s.OwnerID, &s.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, domain.ErrNotFound
	}
	return s, err
}

func (r sessions) Delete(ctx context.Context, id string) error {
	_, err := r.tx.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, id)
	return err
}

type pushTokens repos

func (r pushTokens) Set(ctx context.Context, sessionID, token string) error {
	// The phone may have held this token in an earlier session.
	if err := r.Delete(ctx, token); err != nil {
		return err
	}
	_, err := r.tx.Exec(ctx, `INSERT INTO push_tokens (session_id, token) VALUES ($1, $2)
		ON CONFLICT (session_id) DO UPDATE SET token = excluded.token`, sessionID, token)
	return mapErr(err)
}

func (r pushTokens) ListActive(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := r.tx.Query(ctx, `SELECT p.token FROM push_tokens p JOIN sessions s ON s.id = p.session_id
		WHERE s.expires_at > $1 ORDER BY p.token`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r pushTokens) Delete(ctx context.Context, token string) error {
	_, err := r.tx.Exec(ctx, `DELETE FROM push_tokens WHERE token = $1`, token)
	return err
}

type enrolments repos

func (r enrolments) Set(ctx context.Context, id domain.DeviceID, codeHash []byte, expires time.Time) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO enrolments (device_id, code_hash, expires_at) VALUES ($1, $2, $3)
		ON CONFLICT (device_id) DO UPDATE SET code_hash = excluded.code_hash, expires_at = excluded.expires_at`,
		id, codeHash, expires)
	return mapErr(err)
}

func (r enrolments) Take(ctx context.Context, id domain.DeviceID, codeHash []byte, now time.Time) error {
	tag, err := r.tx.Exec(ctx, `DELETE FROM enrolments WHERE device_id = $1 AND code_hash = $2 AND expires_at > $3`,
		id, codeHash, now)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrUnauthorized
	}
	return err
}

func (r enrolments) Cancel(ctx context.Context, id domain.DeviceID) error {
	_, err := r.tx.Exec(ctx, `DELETE FROM enrolments WHERE device_id = $1`, id)
	return err
}

func (r enrolments) AddCertificate(ctx context.Context, id domain.DeviceID, serial string, expires time.Time) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO certificates (serial, device_id, expires_at) VALUES ($1, $2, $3)`, serial, id, expires)
	return mapErr(err)
}

func (r enrolments) Revoked(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := r.tx.Query(ctx, `SELECT c.serial FROM certificates c JOIN devices d ON d.id = c.device_id
		WHERE d.state = 'revoked' AND c.expires_at > $1 ORDER BY c.serial`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

type devices repos

func (r devices) Create(ctx context.Context, d domain.Device) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO devices (id, room_id, state) VALUES ($1, $2, $3)`, d.ID, d.RoomID, d.State)
	return mapErr(err)
}

func (r devices) Revoke(ctx context.Context, id domain.DeviceID) error {
	tag, err := r.tx.Exec(ctx, `UPDATE devices SET state = 'revoked' WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrUnknownDevice
	}
	return err
}

const deviceColumns = `id, room_id, state, last_seen, firmware_version, uptime_s, free_heap_bytes, rssi, reset_reason, buffered`

func scanDevice(row pgx.Row) (domain.Device, error) {
	var d domain.Device
	var lastSeen *time.Time
	err := row.Scan(&d.ID, &d.RoomID, &d.State, &lastSeen, &d.Health.FirmwareVersion, &d.Health.UptimeS,
		&d.Health.FreeHeapBytes, &d.Health.RSSI, &d.Health.ResetReason, &d.Health.Buffered)
	if lastSeen != nil {
		d.LastSeen = *lastSeen
	}
	return d, err
}

func (r devices) Get(ctx context.Context, id domain.DeviceID) (domain.Device, error) {
	d, err := scanDevice(r.tx.QueryRow(ctx, `SELECT `+deviceColumns+` FROM devices WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return d, domain.ErrUnknownDevice
	}
	return d, err
}

func (r devices) MarkSeen(ctx context.Context, id domain.DeviceID, at time.Time, h domain.Health) error {
	_, err := r.tx.Exec(ctx, `UPDATE devices SET last_seen = $2, firmware_version = $3, uptime_s = $4,
		free_heap_bytes = $5, rssi = $6, reset_reason = $7, buffered = $8 WHERE id = $1`,
		id, at, h.FirmwareVersion, h.UptimeS, h.FreeHeapBytes, h.RSSI, h.ResetReason, h.Buffered)
	return err
}

func (r devices) ListActive(ctx context.Context) ([]domain.Device, error) {
	rows, err := r.tx.Query(ctx, `SELECT `+deviceColumns+` FROM devices WHERE state = 'active' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Device, error) { return scanDevice(row) })
}

type readings repos

const readingColumns = `device_id, seq, measured_at, co2, pm25, temperature_c, humidity_pct, warming_up`

func scanReading(row pgx.CollectableRow) (domain.Reading, error) {
	var rd domain.Reading
	err := row.Scan(&rd.Device, &rd.Seq, &rd.MeasuredAt, &rd.CO2, &rd.PM25, &rd.TemperatureC, &rd.HumidityPct, &rd.WarmingUp)
	return rd, err
}

func (r readings) Add(ctx context.Context, rd domain.Reading, receivedAt time.Time) (bool, error) {
	tag, err := r.tx.Exec(ctx, `INSERT INTO readings (device_id, seq, measured_at, received_at, co2, pm25,
		temperature_c, humidity_pct, warming_up) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (device_id, seq) DO NOTHING`,
		rd.Device, int64(rd.Seq), rd.MeasuredAt, receivedAt, rd.CO2, rd.PM25, rd.TemperatureC, rd.HumidityPct, rd.WarmingUp) //nolint:gosec // Validate caps Seq at MaxInt64
	if err != nil {
		return false, fmt.Errorf("insert reading: %w", mapErr(err))
	}
	return tag.RowsAffected() == 1, nil
}

func (r readings) Latest(ctx context.Context) ([]domain.Reading, error) {
	// One index lookup per device instead of scanning every reading.
	rows, err := r.tx.Query(ctx, `SELECT r.* FROM devices d CROSS JOIN LATERAL (
		SELECT `+readingColumns+` FROM readings WHERE device_id = d.id ORDER BY measured_at DESC LIMIT 1) r
		ORDER BY d.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanReading)
}

// maxRangeRows bounds one history query: 24 h at a 30 s interval is 2,880 rows.
const maxRangeRows = 10_000

func (r readings) Range(ctx context.Context, id domain.DeviceID, from, to time.Time) ([]domain.Reading, error) {
	rows, err := r.tx.Query(ctx, `SELECT `+readingColumns+` FROM readings
		WHERE device_id = $1 AND measured_at >= $2 AND measured_at < $3 ORDER BY measured_at LIMIT $4`,
		id, from, to, maxRangeRows)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanReading)
}

type alerts repos

const alertColumns = `id, device_id, metric, value, opened_at, cleared_at`

func scanAlert(row pgx.CollectableRow) (domain.Alert, error) {
	var a domain.Alert
	var cleared *time.Time
	err := row.Scan(&a.ID, &a.Device, &a.Metric, &a.Value, &a.OpenedAt, &cleared)
	if cleared != nil {
		a.ClearedAt = *cleared
	}
	return a, err
}

func (r alerts) one(ctx context.Context, sql string, args ...any) (domain.Alert, error) {
	rows, err := r.tx.Query(ctx, sql, args...)
	if err != nil {
		return domain.Alert{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanAlert)
}

func (r alerts) Open(ctx context.Context, a domain.Alert) (domain.Alert, error) {
	a, err := r.one(ctx, `INSERT INTO alerts (device_id, metric, value, opened_at) VALUES ($1, $2, $3, $4)
		RETURNING `+alertColumns, a.Device, a.Metric, a.Value, a.OpenedAt)
	return a, mapErr(err)
}

func (r alerts) Clear(ctx context.Context, id domain.DeviceID, m domain.Metric, at time.Time) (domain.Alert, error) {
	a, err := r.one(ctx, `UPDATE alerts SET cleared_at = $3 WHERE device_id = $1 AND metric = $2
		AND cleared_at IS NULL RETURNING `+alertColumns, id, m, at)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, fmt.Errorf("no open %s alert for %s", m, id)
	}
	return a, err
}

func (r alerts) ListOpen(ctx context.Context) ([]domain.Alert, error) {
	rows, err := r.tx.Query(ctx, `SELECT `+alertColumns+` FROM alerts WHERE cleared_at IS NULL ORDER BY opened_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAlert)
}
