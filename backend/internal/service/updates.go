package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// Updates keeps firmware releases and rolls them out.
type Updates struct {
	uow      domain.UnitOfWork
	verifier domain.ImageVerifier // nil when no release key is set
	now      func() time.Time
}

func NewUpdates(uow domain.UnitOfWork, verifier domain.ImageVerifier, now func() time.Time) *Updates {
	return &Updates{uow: uow, verifier: verifier, now: now}
}

func (u *Updates) Upload(ctx context.Context, image []byte) (domain.Release, error) {
	if u.verifier == nil {
		return domain.Release{}, domain.ErrUpdatesOff
	}
	version, err := u.verifier.Verify(image)
	if err != nil {
		return domain.Release{}, err
	}
	if _, err := domain.CompareVersions(version, version); err != nil {
		return domain.Release{}, err
	}
	sum := sha256.Sum256(image)
	r := domain.Release{Version: version, SHA256: hex.EncodeToString(sum[:]), Size: len(image), UploadedAt: u.now()}
	return r, u.uow.Do(ctx, func(tx domain.Tx) error { return tx.Releases().Add(ctx, r, image) })
}

func (u *Updates) Releases(ctx context.Context) ([]domain.Release, error) {
	var out []domain.Release
	err := u.uow.Do(ctx, func(tx domain.Tx) (err error) {
		out, err = tx.Releases().List(ctx)
		return err
	})
	return out, err
}

func (u *Updates) Image(ctx context.Context, sha string) ([]byte, error) {
	var out []byte
	err := u.uow.Do(ctx, func(tx domain.Tx) (err error) {
		out, err = tx.Releases().Image(ctx, sha)
		return err
	})
	return out, err
}

// Rollout returns the latest one.
func (u *Updates) Rollout(ctx context.Context) (domain.Rollout, error) {
	var out domain.Rollout
	err := u.uow.Do(ctx, func(tx domain.Tx) (err error) {
		out, err = tx.Rollouts().Latest(ctx)
		return err
	})
	return out, err
}

// Start begins a rollout. It refuses to go back: devices would not install an
// older version anyway.
func (u *Updates) Start(ctx context.Context, version string, budget int) (domain.Rollout, error) {
	var out domain.Rollout
	err := u.uow.Do(ctx, func(tx domain.Tx) error {
		last, err := tx.Rollouts().Latest(ctx)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err == nil {
			if last.State == domain.RolloutRunning {
				return fmt.Errorf("%w: %s is still being rolled out", domain.ErrRolloutNotReady, last.Version)
			}
			order, err := domain.CompareVersions(version, last.Version)
			if err != nil {
				return err
			}
			if order < 0 {
				return fmt.Errorf("%w: %s is older than %s", domain.ErrInvalidRollout, version, last.Version)
			}
		}
		if _, err := findRelease(ctx, tx, version); err != nil {
			return err
		}
		fleet, err := activeDevices(ctx, tx)
		if err != nil {
			return err
		}
		if out, err = domain.NewRollout(version, budget, fleet, u.now()); err != nil {
			return err
		}
		return tx.Rollouts().Save(ctx, &out)
	})
	return out, err
}

func (u *Updates) Advance(ctx context.Context) (domain.Rollout, error) {
	return u.change(ctx, func(tx domain.Tx, r *domain.Rollout) error {
		fleet, err := activeDevices(ctx, tx)
		if err != nil {
			return err
		}
		return r.Advance(fleet)
	})
}

func (u *Updates) Halt(ctx context.Context) (domain.Rollout, error) {
	return u.change(ctx, func(_ domain.Tx, r *domain.Rollout) error {
		r.Halt()
		return nil
	})
}

func (u *Updates) change(ctx context.Context, fn func(domain.Tx, *domain.Rollout) error) (domain.Rollout, error) {
	var out domain.Rollout
	err := u.uow.Do(ctx, func(tx domain.Tx) (err error) {
		if out, err = tx.Rollouts().Latest(ctx); err != nil {
			return err
		}
		if err := fn(tx, &out); err != nil {
			return err
		}
		return tx.Rollouts().Save(ctx, &out)
	})
	return out, err
}

// Offer returns the release a device should install, or ErrNotFound.
func (u *Updates) Offer(ctx context.Context, id string) (domain.Release, error) {
	var out domain.Release
	did, err := domain.ParseDeviceID(id)
	if err != nil {
		return out, err
	}
	err = u.uow.Do(ctx, func(tx domain.Tx) error {
		r, err := tx.Rollouts().Latest(ctx)
		if err != nil {
			return err
		}
		if !r.Offers(did) {
			return domain.ErrNotFound
		}
		out, err = findRelease(ctx, tx, r.Version)
		return err
	})
	return out, err
}

func findRelease(ctx context.Context, tx domain.Tx, version string) (domain.Release, error) {
	all, err := tx.Releases().List(ctx)
	if err != nil {
		return domain.Release{}, err
	}
	for _, r := range all {
		if r.Version == version {
			return r, nil
		}
	}
	return domain.Release{}, fmt.Errorf("%w: release %s", domain.ErrNotFound, version)
}

func activeDevices(ctx context.Context, tx domain.Tx) ([]domain.DeviceID, error) {
	devices, err := tx.Devices().ListActive(ctx)
	if err != nil {
		return nil, err
	}
	var ids []domain.DeviceID
	for _, d := range devices {
		ids = append(ids, d.ID)
	}
	return ids, nil
}

// observeVersion tells the running rollout, if any, what a device runs.
func observeVersion(ctx context.Context, tx domain.Tx, id domain.DeviceID, version string, now time.Time) error {
	r, err := tx.Rollouts().Latest(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil || !r.Observe(id, version, now) {
		return err
	}
	return tx.Rollouts().Save(ctx, &r)
}

func dropFromRollout(ctx context.Context, tx domain.Tx, id domain.DeviceID) error {
	r, err := tx.Rollouts().Latest(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil || !r.Drop(id) {
		return err
	}
	return tx.Rollouts().Save(ctx, &r)
}
