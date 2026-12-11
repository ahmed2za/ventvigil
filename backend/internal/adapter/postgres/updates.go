package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

type releases repos

func (r releases) Add(ctx context.Context, rel domain.Release, image []byte) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO releases (version, sha256, image, uploaded_at) VALUES ($1, $2, $3, $4)`,
		rel.Version, rel.SHA256, image, rel.UploadedAt)
	return mapErr(err)
}

func (r releases) List(ctx context.Context) ([]domain.Release, error) {
	rows, err := r.tx.Query(ctx, `SELECT version, sha256, length(image), uploaded_at FROM releases ORDER BY uploaded_at DESC, version`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Release])
}

func (r releases) Image(ctx context.Context, sha string) ([]byte, error) {
	var image []byte
	err := r.tx.QueryRow(ctx, `SELECT image FROM releases WHERE sha256 = $1`, sha).Scan(&image)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return image, err
}

type rollouts repos

// Latest locks the rollout until the transaction ends: readings and the owner
// both change it.
func (r rollouts) Latest(ctx context.Context) (domain.Rollout, error) {
	var o domain.Rollout
	err := r.tx.QueryRow(ctx, `SELECT id, version, percent, budget, state, started_at FROM rollouts
		ORDER BY id DESC LIMIT 1 FOR UPDATE`).Scan(&o.ID, &o.Version, &o.Percent, &o.Budget, &o.State, &o.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, domain.ErrNotFound
	}
	if err != nil {
		return o, err
	}
	rows, err := r.tx.Query(ctx, `SELECT device_id, seen, outcome FROM rollout_devices WHERE rollout_id = $1 ORDER BY position`, o.ID)
	if err != nil {
		return o, err
	}
	o.Devices, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.RolloutDevice, error) {
		var d domain.RolloutDevice
		var seen *time.Time
		err := row.Scan(&d.Device, &seen, &d.Outcome)
		if seen != nil {
			d.Seen = *seen
		}
		return d, err
	})
	return o, err
}

func (r rollouts) Save(ctx context.Context, o *domain.Rollout) error {
	var err error
	if o.ID == 0 {
		err = r.tx.QueryRow(ctx, `INSERT INTO rollouts (version, percent, budget, state, started_at)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, o.Version, o.Percent, o.Budget, o.State, o.StartedAt).Scan(&o.ID)
	} else {
		_, err = r.tx.Exec(ctx, `UPDATE rollouts SET percent = $2, state = $3 WHERE id = $1`, o.ID, o.Percent, o.State)
	}
	if err != nil {
		return mapErr(err)
	}
	kept := make([]string, 0, len(o.Devices))
	for _, d := range o.Devices {
		kept = append(kept, string(d.Device))
	}
	if _, err := r.tx.Exec(ctx, `DELETE FROM rollout_devices WHERE rollout_id = $1 AND device_id <> ALL($2)`, o.ID, kept); err != nil {
		return err
	}
	for i, d := range o.Devices {
		var seen *time.Time
		if !d.Seen.IsZero() {
			seen = &d.Seen
		}
		_, err := r.tx.Exec(ctx, `INSERT INTO rollout_devices (rollout_id, device_id, position, seen, outcome) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (rollout_id, device_id) DO UPDATE SET seen = excluded.seen, outcome = excluded.outcome`,
			o.ID, d.Device, i, seen, d.Outcome)
		if err != nil {
			return mapErr(err)
		}
	}
	return nil
}
