package domain

import (
	"fmt"
	"regexp"
	"time"
)

// DeviceID is "vv-" followed by the 12 lowercase hex digits of the board's MAC.
type DeviceID string

var deviceIDPattern = regexp.MustCompile(`^vv-[0-9a-f]{12}$`)

func ParseDeviceID(s string) (DeviceID, error) {
	if !deviceIDPattern.MatchString(s) {
		return "", fmt.Errorf("%w: %q", ErrInvalidDeviceID, s)
	}
	return DeviceID(s), nil
}

// Certificate is a device's identity, in PEM. Root is what it trusts the broker by.
type Certificate struct {
	Serial    string // hex
	ExpiresAt time.Time
	Chain     string
	Root      string
}

type DeviceState string

const (
	DeviceActive  DeviceState = "active"
	DeviceRevoked DeviceState = "revoked"
)

type Device struct {
	ID       DeviceID
	RoomID   string
	State    DeviceState
	LastSeen time.Time // zero until the first reading arrives
	Health   Health
}

// OfflineAfter is how many missed publish intervals mark a device offline.
const OfflineAfter = 3

func (d Device) IsOffline(now time.Time, interval time.Duration) bool {
	return !d.LastSeen.IsZero() && now.Sub(d.LastSeen) > OfflineAfter*interval
}
