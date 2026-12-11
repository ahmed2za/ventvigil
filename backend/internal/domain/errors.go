package domain

import "errors"

var (
	ErrInvalidDeviceID  = errors.New("invalid device id")
	ErrInvalidReading   = errors.New("invalid reading")
	ErrInvalidThreshold = errors.New("invalid threshold")
	ErrInvalidRoom      = errors.New("invalid room")
	ErrInvalidOwner     = errors.New("invalid owner")
	ErrUnknownDevice    = errors.New("unknown device")
	ErrDeviceRevoked    = errors.New("device revoked")
	ErrNotFound         = errors.New("not found")
	ErrConflict         = errors.New("already exists")
	ErrUnauthorized     = errors.New("unauthorized")
	ErrRateLimited      = errors.New("too many attempts")
	ErrInvalidRange     = errors.New("invalid time range")
	ErrInvalidPushToken = errors.New("invalid push token")
	ErrInvalidCSR       = errors.New("invalid certificate request")
	ErrInvalidImage     = errors.New("invalid firmware image")
	ErrInvalidRollout   = errors.New("invalid rollout")
	ErrRolloutNotReady  = errors.New("the rollout cannot go on")
	ErrUpdatesOff       = errors.New("set VENTVIGIL_RELEASE_KEY to accept firmware")
	ErrPushTokenGone    = errors.New("push token no longer registered")
)
