package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

type fakeIssuer struct {
	revoked []string
	err     error
}

func (f *fakeIssuer) PublishRevoked(serials []string) error {
	if f.err == nil {
		f.revoked = serials
	}
	return f.err
}

func (*fakeIssuer) Issue(id domain.DeviceID, csr []byte) (domain.Certificate, error) {
	if string(csr) != "csr" {
		return domain.Certificate{}, domain.ErrInvalidCSR
	}
	return domain.Certificate{Serial: "1", ExpiresAt: t0.Add(time.Hour), Chain: "signed for " + string(id)}, nil
}

func TestEnrolment(t *testing.T) {
	const other = "vv-000000000001"
	ctx := context.Background()
	clock := t0
	store := newStore(domain.Device{ID: dev, State: domain.DeviceActive}, domain.Device{ID: other, State: domain.DeviceActive})
	e := NewEnrolment(store, nil, &fakeIssuer{}, func() time.Time { return clock })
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

func TestRevoke(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	issuer := &fakeIssuer{}
	e := NewEnrolment(h.store, h.svc, issuer, func() time.Time { return h.clock })
	code, _, err := e.Start(ctx, string(dev))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Complete(ctx, string(dev), code, []byte("csr")); err != nil {
		t.Fatal(err)
	}
	if code, _, err = e.Start(ctx, string(dev)); err != nil {
		t.Fatal(err)
	}
	h.send(t, 600)
	h.clock = h.clock.Add(10 * time.Minute)
	if err := h.svc.CheckOffline(ctx); err != nil {
		t.Fatal(err)
	}
	h.store.alerts = append(h.store.alerts, domain.Alert{ID: 2, Device: "vv-000000000001", Metric: domain.CO2})

	issuer.err = errBoom
	if err := e.Revoke(ctx, string(dev)); !errors.Is(err, errBoom) {
		t.Fatalf("list not written: %v", err)
	}
	issuer.err = nil
	if err := e.Revoke(ctx, string(dev)); err != nil {
		t.Fatalf("second try: %v", err)
	}
	if !slices.Equal(issuer.revoked, []string{"1"}) {
		t.Errorf("revoked: %v", issuer.revoked)
	}
	if open, _ := h.store.Alerts().ListOpen(ctx); len(open) != 1 || open[0].Device == dev {
		t.Errorf("open alerts: %+v", open)
	}
	if last := h.rec.notified[len(h.rec.notified)-1]; last.Type != domain.EventAlertCleared || last.Alert.Device != dev {
		t.Errorf("last notification: %+v", last)
	}
	if err := h.svc.Handle(ctx, domain.Reading{Device: dev, Seq: 99, MeasuredAt: h.clock, CO2: 600, PM25: 3, TemperatureC: 21, HumidityPct: 40}); !errors.Is(err, domain.ErrDeviceRevoked) {
		t.Errorf("reading after revocation: %v", err)
	}
	if _, err := e.Complete(ctx, string(dev), code, []byte("csr")); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("pending code after revocation: %v", err)
	}

	h.clock = t0.Add(2 * time.Hour)
	if err := e.PublishRevoked(ctx); err != nil || len(issuer.revoked) != 0 {
		t.Errorf("expired certificate still listed: %v %v", issuer.revoked, err)
	}
	h.store.failOn = "Revoked"
	if err := e.PublishRevoked(ctx); !errors.Is(err, errBoom) {
		t.Errorf("database error: %v", err)
	}
	if err := e.Revoke(ctx, "vv-ffffffffffff"); !errors.Is(err, domain.ErrUnknownDevice) {
		t.Errorf("unknown device: %v", err)
	}
	if err := e.Revoke(ctx, "bad"); !errors.Is(err, domain.ErrInvalidDeviceID) {
		t.Errorf("bad id: %v", err)
	}
}

func TestUnrecordedCertificateIsNotHandedOut(t *testing.T) {
	ctx := context.Background()
	store := newStore(domain.Device{ID: dev, State: domain.DeviceActive})
	e := NewEnrolment(store, nil, &fakeIssuer{}, func() time.Time { return t0 })
	code, _, err := e.Start(ctx, string(dev))
	if err != nil {
		t.Fatal(err)
	}
	store.failOn = "AddCertificate"
	if _, err := e.Complete(ctx, string(dev), code, []byte("csr")); !errors.Is(err, errBoom) {
		t.Fatalf("got %v", err)
	}
}
