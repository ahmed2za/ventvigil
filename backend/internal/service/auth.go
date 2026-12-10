package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const (
	SessionTTL     = 7 * 24 * time.Hour
	maxFailures    = 5
	failureWindow  = 15 * time.Minute
	idBytes        = 12
	secretBytes    = 32
	maxTrackedKeys = 10_000
)

// Auth signs owners in and checks session tokens. A token is "<id>.<secret>":
// the id finds the session row, and the secret is compared against its stored
// SHA-256 in constant time, so a database leak does not leak usable tokens.
type Auth struct {
	uow     domain.UnitOfWork
	hasher  domain.PasswordHasher
	now     func() time.Time
	dummy   string // hash verified when the email is unknown, to keep timing flat
	limiter *limiter
}

func NewAuth(uow domain.UnitOfWork, hasher domain.PasswordHasher, now func() time.Time) (*Auth, error) {
	dummy, err := hasher.Hash("not-a-real-password")
	if err != nil {
		return nil, err
	}
	return &Auth{uow: uow, hasher: hasher, now: now, dummy: dummy, limiter: &limiter{seen: map[string]window{}}}, nil
}

// EnsureOwner creates the owner unless the email already exists. Used to
// bootstrap the first account from configuration.
func (a *Auth) EnsureOwner(ctx context.Context, email, password string) error {
	email, err := domain.NormalizeEmail(email)
	if err != nil {
		return err
	}
	if err := domain.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := a.hasher.Hash(password)
	if err != nil {
		return err
	}
	err = a.uow.Do(ctx, func(tx domain.Tx) error {
		_, err := tx.Owners().Create(ctx, email, hash)
		return err
	})
	if errors.Is(err, domain.ErrConflict) {
		return nil
	}
	return err
}

// SignIn returns a new session token. client identifies the caller (its IP)
// for rate limiting alongside the email.
func (a *Auth) SignIn(ctx context.Context, email, password, client string) (string, time.Time, error) {
	now := a.now()
	email = strings.ToLower(strings.TrimSpace(email))
	keys := []string{"email:" + email, "client:" + client}
	if !a.limiter.allow(keys, now) {
		return "", time.Time{}, domain.ErrRateLimited
	}
	if len(password) > 256 {
		password = password[:256] // bound hashing cost; such a password never matches anyway
	}
	var owner domain.Owner
	err := a.uow.Do(ctx, func(tx domain.Tx) (err error) {
		owner, err = tx.Owners().ByEmail(ctx, email)
		return err
	})
	hash := owner.PasswordHash
	if errors.Is(err, domain.ErrNotFound) {
		hash = a.dummy
	} else if err != nil {
		return "", time.Time{}, err
	}
	ok, verr := a.hasher.Verify(hash, password)
	if verr != nil {
		return "", time.Time{}, verr
	}
	if !ok || owner.ID == 0 {
		a.limiter.fail(keys, now)
		return "", time.Time{}, domain.ErrUnauthorized
	}
	a.limiter.reset(keys[0])

	id, secret := random(idBytes), random(secretBytes)
	sum := sha256.Sum256([]byte(secret))
	s := domain.Session{ID: id, SecretHash: sum[:], OwnerID: owner.ID, ExpiresAt: now.Add(SessionTTL)}
	if err := a.uow.Do(ctx, func(tx domain.Tx) error { return tx.Sessions().Create(ctx, s) }); err != nil {
		return "", time.Time{}, fmt.Errorf("create session: %w", err)
	}
	return id + "." + secret, s.ExpiresAt, nil
}

// Authenticate returns the owner ID for a valid, unexpired token.
func (a *Auth) Authenticate(ctx context.Context, token string) (int64, error) {
	s, secret, err := a.lookup(ctx, token)
	if err != nil {
		return 0, err
	}
	sum := sha256.Sum256([]byte(secret))
	if subtle.ConstantTimeCompare(sum[:], s.SecretHash) != 1 || !a.now().Before(s.ExpiresAt) {
		return 0, domain.ErrUnauthorized
	}
	return s.OwnerID, nil
}

func (a *Auth) SignOut(ctx context.Context, token string) error {
	if _, err := a.Authenticate(ctx, token); err != nil {
		return err
	}
	id, _, _ := strings.Cut(token, ".")
	return a.uow.Do(ctx, func(tx domain.Tx) error { return tx.Sessions().Delete(ctx, id) })
}

// RegisterPush sends alerts for this session to the phone with pushToken.
func (a *Auth) RegisterPush(ctx context.Context, token, pushToken string) error {
	if pushToken == "" || len(pushToken) > domain.MaxPushToken {
		return domain.ErrInvalidPushToken
	}
	if _, err := a.Authenticate(ctx, token); err != nil {
		return err
	}
	id, _, _ := strings.Cut(token, ".")
	return a.uow.Do(ctx, func(tx domain.Tx) error { return tx.PushTokens().Set(ctx, id, pushToken) })
}

func (a *Auth) lookup(ctx context.Context, token string) (domain.Session, string, error) {
	id, secret, ok := strings.Cut(token, ".")
	enc := base64.RawURLEncoding
	if !ok || len(id) != enc.EncodedLen(idBytes) || len(secret) != enc.EncodedLen(secretBytes) {
		return domain.Session{}, "", domain.ErrUnauthorized
	}
	var s domain.Session
	err := a.uow.Do(ctx, func(tx domain.Tx) (err error) {
		s, err = tx.Sessions().Get(ctx, id)
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return s, "", domain.ErrUnauthorized
	}
	return s, secret, err
}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand.Read never fails on supported platforms
	return base64.RawURLEncoding.EncodeToString(b)
}

// limiter allows maxFailures failed sign-ins per key per failureWindow.
// shortcut: in-memory and per process; move it to Redis or the database if the
// API ever runs as more than one replica.
type limiter struct {
	mu   sync.Mutex
	seen map[string]window
}

type window struct {
	start    time.Time
	failures int
}

func (l *limiter) allow(keys []string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		if w, ok := l.seen[k]; ok && now.Sub(w.start) < failureWindow && w.failures >= maxFailures {
			return false
		}
	}
	return true
}

func (l *limiter) fail(keys []string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.seen) >= maxTrackedKeys {
		for k, w := range l.seen {
			if now.Sub(w.start) >= failureWindow {
				delete(l.seen, k)
			}
		}
	}
	for _, k := range keys {
		w := l.seen[k]
		if now.Sub(w.start) >= failureWindow {
			w = window{start: now}
		}
		w.failures++
		l.seen[k] = w
	}
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seen, key)
}
