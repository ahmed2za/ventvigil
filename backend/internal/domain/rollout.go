package domain

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Release is a signed firmware image the backend accepted.
type Release struct {
	Version    string
	SHA256     string // hex, of the whole file
	Size       int
	UploadedAt time.Time
}

// CompareVersions orders versions written as 1.2.3.
func CompareVersions(a, b string) (int, error) {
	x, err := parseVersion(a)
	if err != nil {
		return 0, err
	}
	y, err := parseVersion(b)
	if err != nil {
		return 0, err
	}
	return slices.Compare(x, y), nil
}

func parseVersion(s string) ([]uint64, error) {
	var out []uint64
	for _, part := range strings.Split(s, ".") {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return nil, fmt.Errorf("%w: version %q is not like 1.2.3", ErrInvalidImage, s)
		}
		out = append(out, n)
	}
	if len(out) != 3 {
		return nil, fmt.Errorf("%w: version %q is not like 1.2.3", ErrInvalidImage, s)
	}
	return out, nil
}

type RolloutState string

const (
	RolloutRunning   RolloutState = "running"
	RolloutHalted    RolloutState = "halted"
	RolloutCompleted RolloutState = "completed"
)

type Outcome string

const (
	UpdatePending Outcome = "pending"
	UpdateDone    Outcome = "updated"
	UpdateFailed  Outcome = "failed"
)

// UpdateDeadline is how long a device that is online may keep reporting its
// old version. The device itself gives up on a bad image after five minutes.
const UpdateDeadline = 10 * time.Minute

type RolloutDevice struct {
	Device  DeviceID
	Seen    time.Time // first reading since it was picked; zero until then
	Outcome Outcome
}

// Rollout brings one release to the fleet, a share of it at a time.
type Rollout struct {
	ID        int64 // 0 until stored
	Version   string
	Percent   int
	Budget    int // failures it survives
	State     RolloutState
	StartedAt time.Time
	Devices   []RolloutDevice // the ones picked so far
}

var rolloutStages = []int{10, 50, 100}

func NewRollout(version string, budget int, fleet []DeviceID, now time.Time) (Rollout, error) {
	if budget < 0 {
		return Rollout{}, fmt.Errorf("%w: the failure budget cannot be negative", ErrInvalidRollout)
	}
	if len(fleet) == 0 {
		return Rollout{}, fmt.Errorf("%w: there are no devices", ErrInvalidRollout)
	}
	r := Rollout{Version: version, Budget: budget, State: RolloutRunning, StartedAt: now}
	r.pick(fleet, rolloutStages[0])
	return r, nil
}

// Advance moves to the next stage. The current one has to have proven itself:
// half of it updated, and nothing that is online still at it.
func (r *Rollout) Advance(fleet []DeviceID) error {
	if r.State != RolloutRunning {
		return fmt.Errorf("%w: it is %s", ErrRolloutNotReady, r.State)
	}
	next := slices.Index(rolloutStages, r.Percent) + 1
	if next == len(rolloutStages) {
		return fmt.Errorf("%w: it has reached every device", ErrRolloutNotReady)
	}
	updated := 0
	for _, d := range r.Devices {
		switch {
		case d.Outcome == UpdateDone:
			updated++
		case d.Outcome == UpdatePending && !d.Seen.IsZero():
			return fmt.Errorf("%w: %s is still updating", ErrRolloutNotReady, d.Device)
		}
	}
	if 2*updated < len(r.Devices) {
		return fmt.Errorf("%w: only %d of %d devices have updated", ErrRolloutNotReady, updated, len(r.Devices))
	}
	r.pick(fleet, rolloutStages[next])
	r.settle()
	return nil
}

func (r *Rollout) Halt() {
	if r.State == RolloutRunning {
		r.State = RolloutHalted
	}
}

// pick adds devices up to the share. The order looks random but is the same
// every time for one version, so a later stage contains the earlier ones.
func (r *Rollout) pick(fleet []DeviceID, percent int) {
	r.Percent = percent
	order := slices.SortedFunc(slices.Values(fleet), func(a, b DeviceID) int {
		x, y := sha256.Sum256([]byte(r.Version+string(a))), sha256.Sum256([]byte(r.Version+string(b)))
		return cmp.Or(slices.Compare(x[:], y[:]), cmp.Compare(a, b))
	})
	for _, id := range order[:(len(order)*percent+99)/100] {
		if r.find(id) == nil {
			r.Devices = append(r.Devices, RolloutDevice{Device: id, Outcome: UpdatePending})
		}
	}
}

func (r *Rollout) find(id DeviceID) *RolloutDevice {
	for i := range r.Devices {
		if r.Devices[i].Device == id {
			return &r.Devices[i]
		}
	}
	return nil
}

// Offers reports whether a device should install the release now.
func (r *Rollout) Offers(id DeviceID) bool {
	d := r.find(id)
	return r.State == RolloutRunning && d != nil && d.Outcome == UpdatePending
}

// Observe takes in the version a device reports with a reading, and tells
// whether that changed anything.
func (r *Rollout) Observe(id DeviceID, version string, now time.Time) bool {
	d := r.find(id)
	if r.State != RolloutRunning || d == nil {
		return false
	}
	before := *d
	if d.Seen.IsZero() {
		d.Seen = now
	}
	switch {
	case version == r.Version:
		d.Outcome = UpdateDone
	case d.Outcome == UpdateDone, now.Sub(d.Seen) >= UpdateDeadline:
		d.Outcome = UpdateFailed // it went back, or never got there
	}
	if *d == before {
		return false
	}
	r.settle()
	return true
}

// Drop leaves out a device that was revoked, so nothing waits for it. It tells
// whether that changed anything.
func (r *Rollout) Drop(id DeviceID) bool {
	if r.State != RolloutRunning || r.find(id) == nil {
		return false
	}
	r.Devices = slices.DeleteFunc(r.Devices, func(d RolloutDevice) bool { return d.Device == id })
	r.settle()
	return true
}

func (r *Rollout) settle() {
	pending, failed := 0, 0
	for _, d := range r.Devices {
		switch d.Outcome {
		case UpdatePending:
			pending++
		case UpdateFailed:
			failed++
		}
	}
	switch {
	case failed > r.Budget:
		r.State = RolloutHalted
	case pending == 0 && r.Percent == 100:
		r.State = RolloutCompleted
	}
}
