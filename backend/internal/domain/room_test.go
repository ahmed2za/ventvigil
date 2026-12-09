package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNewRoom(t *testing.T) {
	r, err := NewRoom("living-room", "  Living room ")
	if err != nil || r.Name != "Living room" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := NewRoom("غرفة", "x"); !errors.Is(err, ErrInvalidRoom) {
		t.Fatal("non-slug id accepted")
	}
	for _, name := range []string{"", "   ", strings.Repeat("a", 65), "\xff"} {
		if _, err := NewRoom("ok", name); !errors.Is(err, ErrInvalidRoom) {
			t.Errorf("name %q accepted", name)
		}
	}
	if r, err := NewRoom("study", "غرفة المكتب"); err != nil || r.Name != "غرفة المكتب" {
		t.Fatal("unicode name rejected")
	}
}

func TestNormalizeEmail(t *testing.T) {
	if e, err := NormalizeEmail(" Owner@Example.com "); err != nil || e != "owner@example.com" {
		t.Fatalf("%q %v", e, err)
	}
	for _, bad := range []string{"", "nope", "a@b.c <x@y.z>", "Name <a@b.c>", strings.Repeat("a", 250) + "@b.cd"} {
		if _, err := NormalizeEmail(bad); !errors.Is(err, ErrInvalidOwner) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if ValidatePassword("correct horse battery") != nil {
		t.Fatal("good password rejected")
	}
	for _, bad := range []string{"short", strings.Repeat("x", 257)} {
		if !errors.Is(ValidatePassword(bad), ErrInvalidOwner) {
			t.Errorf("%d-char password accepted", len(bad))
		}
	}
}
