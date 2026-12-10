package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const (
	email    = "owner@example.com"
	password = "correct horse battery"
)

func newAuth(t *testing.T) (*Auth, *memStore, *time.Time) {
	t.Helper()
	clock := t0
	store := newStore()
	a, err := NewAuth(store, plainHasher{}, func() time.Time { return clock })
	if err != nil {
		t.Fatal(err)
	}
	if err := a.EnsureOwner(context.Background(), email, password); err != nil {
		t.Fatal(err)
	}
	return a, store, &clock
}

func TestSignInAndAuthenticate(t *testing.T) {
	a, store, _ := newAuth(t)
	ctx := context.Background()
	token, exp, err := a.SignIn(ctx, " Owner@Example.com ", password, "1.2.3.4")
	if err != nil || !exp.Equal(t0.Add(SessionTTL)) {
		t.Fatalf("sign in: %v", err)
	}
	for _, s := range store.sessions {
		if strings.Contains(token, string(s.SecretHash)) {
			t.Fatal("token stored in clear")
		}
	}
	id, err := a.Authenticate(ctx, token)
	if err != nil || id != 1 {
		t.Fatalf("authenticate: %d %v", id, err)
	}
	if err := a.SignOut(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Authenticate(ctx, token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("token valid after sign-out: %v", err)
	}
}

func TestEnsureOwnerIsIdempotentAndValidates(t *testing.T) {
	a, store, _ := newAuth(t)
	ctx := context.Background()
	if err := a.EnsureOwner(ctx, email, password); err != nil || len(store.owners) != 1 {
		t.Fatalf("second ensure: %v, owners=%d", err, len(store.owners))
	}
	if err := a.EnsureOwner(ctx, "bad", password); !errors.Is(err, domain.ErrInvalidOwner) {
		t.Error("bad email accepted")
	}
	if err := a.EnsureOwner(ctx, "x@example.com", "short"); !errors.Is(err, domain.ErrInvalidOwner) {
		t.Error("short password accepted")
	}
	store.failOn = "CreateOwner"
	if err := a.EnsureOwner(ctx, "x@example.com", password); !errors.Is(err, errBoom) {
		t.Errorf("store error: %v", err)
	}
	if _, err := NewAuth(store, plainHasher{err: errBoom}, time.Now); !errors.Is(err, errBoom) {
		t.Error("hasher error at construction ignored")
	}
}

func TestWrongCredentialsAreUnauthorized(t *testing.T) {
	a, _, _ := newAuth(t)
	ctx := context.Background()
	for _, c := range [][2]string{{email, "wrong password!!"}, {"nobody@example.com", password}, {email, strings.Repeat("x", 300)}} {
		if _, _, err := a.SignIn(ctx, c[0], c[1], "ip"+c[0]); !errors.Is(err, domain.ErrUnauthorized) {
			t.Errorf("%v: %v", c, err)
		}
	}
}

func TestSignInRateLimit(t *testing.T) {
	a, _, clock := newAuth(t)
	ctx := context.Background()
	for range maxFailures {
		_, _, _ = a.SignIn(ctx, email, "wrong password!!", "1.1.1.1")
	}
	// Locked even with the right password, and from another client.
	if _, _, err := a.SignIn(ctx, email, password, "2.2.2.2"); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("not limited: %v", err)
	}
	*clock = clock.Add(failureWindow)
	if _, _, err := a.SignIn(ctx, email, password, "2.2.2.2"); err != nil {
		t.Fatalf("still limited after window: %v", err)
	}
}

func TestLimiterPrunesOldKeys(t *testing.T) {
	l := &limiter{seen: map[string]window{}}
	for i := range maxTrackedKeys {
		l.seen[string(rune(i))] = window{start: t0}
	}
	l.fail([]string{"new"}, t0.Add(failureWindow))
	if len(l.seen) != 1 {
		t.Fatalf("kept %d keys", len(l.seen))
	}
}

func TestAuthenticateRejects(t *testing.T) {
	a, store, clock := newAuth(t)
	ctx := context.Background()
	token, _, err := a.SignIn(ctx, email, password, "ip")
	if err != nil {
		t.Fatal(err)
	}
	id, _, _ := strings.Cut(token, ".")
	tampered := id + "." + strings.Repeat("A", len(token)-len(id)-1)
	for _, bad := range []string{"", "no-dot", "a.b", tampered, "AAAAAAAAAAAAAAAA." + strings.Repeat("A", 43)} {
		if _, err := a.Authenticate(ctx, bad); !errors.Is(err, domain.ErrUnauthorized) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := a.SignOut(ctx, "bad"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Error("sign-out with bad token")
	}
	*clock = t0.Add(SessionTTL)
	if _, err := a.Authenticate(ctx, token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Error("expired token accepted")
	}
	store.failOn = "GetSession"
	if _, err := a.Authenticate(ctx, token); !errors.Is(err, errBoom) {
		t.Error("store error hidden")
	}
}

func TestRegisterPush(t *testing.T) {
	a, store, _ := newAuth(t)
	ctx := context.Background()
	token, _, err := a.SignIn(ctx, email, password, "ip")
	if err != nil {
		t.Fatal(err)
	}
	id, _, _ := strings.Cut(token, ".")
	if err := a.RegisterPush(ctx, token, "phone"); err != nil || store.push[id] != "phone" {
		t.Fatalf("%v %v", store.push, err)
	}
	for _, bad := range []string{"", strings.Repeat("x", domain.MaxPushToken+1)} {
		if err := a.RegisterPush(ctx, token, bad); !errors.Is(err, domain.ErrInvalidPushToken) {
			t.Errorf("%d characters: %v", len(bad), err)
		}
	}
	if err := a.RegisterPush(ctx, "bad", "phone"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("bad session: %v", err)
	}
}

func TestSignInStoreErrors(t *testing.T) {
	for _, method := range []string{"ByEmail", "CreateSession"} {
		a, store, _ := newAuth(t)
		store.failOn = method
		if _, _, err := a.SignIn(context.Background(), email, password, "ip"); !errors.Is(err, errBoom) {
			t.Errorf("%s: %v", method, err)
		}
	}
	a, _, _ := newAuth(t)
	a.hasher = plainHasher{err: errBoom}
	if _, _, err := a.SignIn(context.Background(), email, password, "ip"); !errors.Is(err, errBoom) {
		t.Error("hasher error hidden")
	}
}
