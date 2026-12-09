package domain

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

type Room struct {
	ID   string // URL-safe slug, e.g. "bedroom"
	Name string
}

var roomIDPattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// NewRoom trims the name and validates both fields.
func NewRoom(id, name string) (Room, error) {
	name = strings.TrimSpace(name)
	if !roomIDPattern.MatchString(id) {
		return Room{}, fmt.Errorf("%w: id must match %s", ErrInvalidRoom, roomIDPattern)
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > 64 || !utf8.ValidString(name) {
		return Room{}, fmt.Errorf("%w: name must be 1 to 64 characters", ErrInvalidRoom)
	}
	return Room{ID: id, Name: name}, nil
}
