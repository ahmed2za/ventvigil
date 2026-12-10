package domain

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

type Owner struct {
	ID           int64
	Email        string
	PasswordHash string
}

// Session secrets are never stored: only a SHA-256 of the secret half of the token.
type Session struct {
	ID         string
	SecretHash []byte
	OwnerID    int64
	ExpiresAt  time.Time
}

// MaxPushToken is several times the length of the tokens FCM hands out today.
const MaxPushToken = 1024

const (
	MinPasswordLen = 12
	maxPasswordLen = 256 // bounds hashing cost per request
)

// NormalizeEmail lower-cases and validates an address.
func NormalizeEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 {
		return "", fmt.Errorf("%w: email", ErrInvalidOwner)
	}
	return s, nil
}

func ValidatePassword(pw string) error {
	if n := utf8.RuneCountInString(pw); n < MinPasswordLen || len(pw) > maxPasswordLen {
		return fmt.Errorf("%w: password must be %d to %d characters", ErrInvalidOwner, MinPasswordLen, maxPasswordLen)
	}
	return nil
}
