package service

import (
	"context"
	"crypto/sha256"
	"sync"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// EnrolmentTTL is how long the owner has to set a device up.
const EnrolmentTTL = 15 * time.Minute

// Enrolment gives devices their certificates and takes them back. The owner starts it and gets a
// one-time code, and the device trades that code for a certificate.
type Enrolment struct {
	uow    domain.UnitOfWork
	ingest *Ingest
	issuer domain.CertificateIssuer
	now    func() time.Time

	publishing sync.Mutex // keeps an older list from replacing a newer one
}

func NewEnrolment(uow domain.UnitOfWork, ingest *Ingest, issuer domain.CertificateIssuer, now func() time.Time) *Enrolment {
	return &Enrolment{uow: uow, ingest: ingest, issuer: issuer, now: now}
}

// Start returns a new code for a device and cancels any earlier one.
func (e *Enrolment) Start(ctx context.Context, id string) (string, time.Time, error) {
	did, err := domain.ParseDeviceID(id)
	if err != nil {
		return "", time.Time{}, err
	}
	code, expires := random(secretBytes), e.now().Add(EnrolmentTTL)
	sum := sha256.Sum256([]byte(code))
	err = e.uow.Do(ctx, func(tx domain.Tx) error {
		d, err := tx.Devices().Get(ctx, did)
		if err != nil {
			return err
		}
		if d.State != domain.DeviceActive {
			return domain.ErrDeviceRevoked
		}
		return tx.Enrolments().Set(ctx, did, sum[:], expires)
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return code, expires, nil
}

// Complete uses the code up. If the request cannot be signed the transaction
// rolls back, so the device can try again with the same code.
func (e *Enrolment) Complete(ctx context.Context, id, code string, csr []byte) (domain.Certificate, error) {
	var cert domain.Certificate
	did, err := domain.ParseDeviceID(id)
	if err != nil {
		return cert, err
	}
	sum := sha256.Sum256([]byte(code))
	err = e.uow.Do(ctx, func(tx domain.Tx) error {
		if err := tx.Enrolments().Take(ctx, did, sum[:], e.now()); err != nil {
			return err
		}
		d, err := tx.Devices().Get(ctx, did)
		if err != nil {
			return err
		}
		if d.State != domain.DeviceActive {
			return domain.ErrDeviceRevoked
		}
		if cert, err = e.issuer.Issue(did, csr); err != nil {
			return err
		}
		return tx.Enrolments().AddCertificate(ctx, did, cert.Serial, cert.ExpiresAt)
	})
	return cert, err
}

// Revoke shuts a device out for good. It is safe to repeat, and has to be if
// the list could not be written.
func (e *Enrolment) Revoke(ctx context.Context, id string) error {
	did, err := domain.ParseDeviceID(id)
	if err != nil {
		return err
	}
	if err := e.ingest.Revoke(ctx, did); err != nil {
		return err
	}
	return e.PublishRevoked(ctx)
}

// PublishRevoked brings the broker's list in line with the database.
func (e *Enrolment) PublishRevoked(ctx context.Context) error {
	e.publishing.Lock()
	defer e.publishing.Unlock()
	var serials []string
	err := e.uow.Do(ctx, func(tx domain.Tx) (err error) {
		serials, err = tx.Enrolments().Revoked(ctx, e.now())
		return err
	})
	if err != nil {
		return err
	}
	return e.issuer.PublishRevoked(serials)
}
