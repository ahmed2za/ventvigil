package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

type fakeIssuer struct{}

func (fakeIssuer) Issue(id domain.DeviceID, csr []byte) (domain.Certificate, error) {
	if string(csr) != "csr" {
		return domain.Certificate{}, domain.ErrInvalidCSR
	}
	return domain.Certificate{Chain: "signed for " + string(id)}, nil
}

func TestEnrolment(t *testing.T) {
	const other = "vv-000000000001"
	ctx := context.Background()
	clock := t0
	store := newStore(domain.Device{ID: dev, State: domain.DeviceActive}, domain.Device{ID: other, State: domain.DeviceActive})
	e := NewEnrolment(store, fakeIssuer{}, func() time.Time { return clock })
	start := func() string {
		t.Helper()
		code, expires, err := e.Start(ctx, string(dev))
		if err != nil || !expires.Equal(clock.Add(EnrolmentTTL)) {
			t.Fatalf("start: %v %v", expires, err)
		}
		return code
	}

	old := start()
	code := start()
	for name, c := range map[string]struct{ id, code string }{
		"replaced code":  {string(dev), old},
		"wrong code":     {string(dev), "guess"},
		"another device": {other, code},
	} {
		if _, err := e.Complete(ctx, c.id, c.code, []byte("csr")); !errors.Is(err, domain.ErrUnauthorized) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := e.Complete(ctx, string(dev), code, []byte("junk")); !errors.Is(err, domain.ErrInvalidCSR) {
		t.Errorf("bad request: %v", err)
	}
	cert, err := e.Complete(ctx, string(dev), code, []byte("csr"))
	if err != nil || cert.Chain != "signed for "+string(dev) {
		t.Fatalf("the code did not survive a bad request: %+v %v", cert, err)
	}
	if _, err := e.Complete(ctx, string(dev), code, []byte("csr")); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("code worked twice: %v", err)
	}

	code = start()
	clock = clock.Add(EnrolmentTTL)
	if _, err := e.Complete(ctx, string(dev), code, []byte("csr")); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("expired code: %v", err)
	}

	code = start()
	store.devices[dev] = domain.Device{ID: dev, State: domain.DeviceRevoked}
	if _, err := e.Complete(ctx, string(dev), code, []byte("csr")); !errors.Is(err, domain.ErrDeviceRevoked) {
		t.Errorf("certificate for a revoked device: %v", err)
	}
	if _, _, err := e.Start(ctx, string(dev)); !errors.Is(err, domain.ErrDeviceRevoked) {
		t.Errorf("enrolment for a revoked device: %v", err)
	}
	if _, _, err := e.Start(ctx, "vv-ffffffffffff"); !errors.Is(err, domain.ErrUnknownDevice) {
		t.Errorf("unknown device: %v", err)
	}
	if _, _, err := e.Start(ctx, "bad"); !errors.Is(err, domain.ErrInvalidDeviceID) {
		t.Errorf("bad id: %v", err)
	}
	if _, err := e.Complete(ctx, "bad", code, nil); !errors.Is(err, domain.ErrInvalidDeviceID) {
		t.Errorf("bad id: %v", err)
	}
}
