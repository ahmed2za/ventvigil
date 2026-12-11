package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sort"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

// memStore is an in-memory implementation of every repository port. Do copies
// the state and swaps it in only when fn succeeds, so rollback is real.
type memStore struct {
	rooms    []domain.Room
	owners   []domain.Owner
	sessions map[string]domain.Session
	devices  map[domain.DeviceID]domain.Device
	readings map[domain.DeviceID]map[uint64]domain.Reading
	alerts   []domain.Alert
	push     map[string]string // session id to phone
	enrol    map[domain.DeviceID]enrolment
	certs    []certificate
	releases []domain.Release
	images   map[string][]byte
	rollouts []domain.Rollout
	failOn   string // name of a method that returns errBoom
}

var errBoom = errors.New("boom")

func newStore(devices ...domain.Device) *memStore {
	s := &memStore{
		devices: map[domain.DeviceID]domain.Device{}, readings: map[domain.DeviceID]map[uint64]domain.Reading{},
		sessions: map[string]domain.Session{}, push: map[string]string{},
		enrol: map[domain.DeviceID]enrolment{}, images: map[string][]byte{},
	}
	for _, d := range devices {
		s.devices[d.ID] = d
	}
	return s
}

func (s *memStore) clone() *memStore {
	c := newStore()
	for k, v := range s.devices {
		c.devices[k] = v
	}
	for k, v := range s.readings {
		m := map[uint64]domain.Reading{}
		for seq, r := range v {
			m[seq] = r
		}
		c.readings[k] = m
	}
	c.alerts = append([]domain.Alert(nil), s.alerts...)
	c.rooms = append([]domain.Room(nil), s.rooms...)
	c.owners = append([]domain.Owner(nil), s.owners...)
	for k, v := range s.sessions {
		c.sessions[k] = v
	}
	maps.Copy(c.enrol, s.enrol)
	c.certs = slices.Clone(s.certs)
	c.releases = slices.Clone(s.releases)
	maps.Copy(c.images, s.images)
	c.rollouts = slices.Clone(s.rollouts)
	for k, v := range s.push {
		c.push[k] = v
	}
	c.failOn = s.failOn
	return c
}

func (s *memStore) Do(_ context.Context, fn func(domain.Tx) error) error {
	tx := s.clone()
	if err := fn(tx); err != nil {
		return err
	}
	*s = *tx
	return nil
}

func (s *memStore) Devices() domain.DeviceRepository       { return s }
func (s *memStore) Rooms() domain.RoomRepository           { return roomRepo{s} }
func (s *memStore) Owners() domain.OwnerRepository         { return ownerRepo{s} }
func (s *memStore) Sessions() domain.SessionRepository     { return sessionRepo{s} }
func (s *memStore) PushTokens() domain.PushTokenRepository { return pushRepo{s} }
func (s *memStore) Readings() domain.ReadingRepository     { return readingRepo{s} }
func (s *memStore) Alerts() domain.AlertRepository         { return alertRepo{s} }

func (s *memStore) Releases() domain.ReleaseRepository { return releaseRepo{s} }
func (s *memStore) Rollouts() domain.RolloutRepository { return rolloutRepo{s} }

type releaseRepo struct{ s *memStore }

func (r releaseRepo) Add(_ context.Context, rel domain.Release, image []byte) error {
	if slices.ContainsFunc(r.s.releases, func(x domain.Release) bool { return x.Version == rel.Version }) {
		return domain.ErrConflict
	}
	r.s.releases = append(r.s.releases, rel)
	r.s.images[rel.SHA256] = image
	return nil
}

func (r releaseRepo) List(context.Context) ([]domain.Release, error) {
	return slices.Clone(r.s.releases), r.s.fail("ListReleases")
}

func (r releaseRepo) Image(_ context.Context, sha string) ([]byte, error) {
	b, ok := r.s.images[sha]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return b, nil
}

type rolloutRepo struct{ s *memStore }

func (r rolloutRepo) Latest(context.Context) (domain.Rollout, error) {
	if err := r.s.fail("LatestRollout"); err != nil {
		return domain.Rollout{}, err
	}
	if len(r.s.rollouts) == 0 {
		return domain.Rollout{}, domain.ErrNotFound
	}
	o := r.s.rollouts[len(r.s.rollouts)-1]
	o.Devices = slices.Clone(o.Devices)
	return o, nil
}

func (r rolloutRepo) Save(_ context.Context, o *domain.Rollout) error {
	if o.ID == 0 {
		o.ID = int64(len(r.s.rollouts) + 1)
		r.s.rollouts = append(r.s.rollouts, domain.Rollout{})
	}
	r.s.rollouts[o.ID-1] = *o
	return nil
}

func (s *memStore) fail(name string) error {
	if s.failOn == name {
		return errBoom
	}
	return nil
}

func (s *memStore) Get(_ context.Context, id domain.DeviceID) (domain.Device, error) {
	if err := s.fail("Get"); err != nil {
		return domain.Device{}, err
	}
	d, ok := s.devices[id]
	if !ok {
		return d, domain.ErrUnknownDevice
	}
	return d, nil
}

func (s *memStore) MarkSeen(_ context.Context, id domain.DeviceID, at time.Time, h domain.Health) error {
	if err := s.fail("MarkSeen"); err != nil {
		return err
	}
	d := s.devices[id]
	d.LastSeen, d.Health = at, h
	s.devices[id] = d
	return nil
}

func (s *memStore) Create(_ context.Context, d domain.Device) error {
	if err := s.fail("CreateDevice"); err != nil {
		return err
	}
	if _, ok := s.devices[d.ID]; ok {
		return domain.ErrConflict
	}
	for _, r := range s.rooms {
		if r.ID == d.RoomID {
			s.devices[d.ID] = d
			return nil
		}
	}
	return domain.ErrNotFound
}

func (s *memStore) Revoke(_ context.Context, id domain.DeviceID) error {
	d, ok := s.devices[id]
	if !ok {
		return domain.ErrUnknownDevice
	}
	d.State = domain.DeviceRevoked
	s.devices[id] = d
	return nil
}

func (s *memStore) ListActive(context.Context) ([]domain.Device, error) {
	if err := s.fail("ListActive"); err != nil {
		return nil, err
	}
	var out []domain.Device
	for _, d := range s.devices {
		if d.State == domain.DeviceActive {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

type readingRepo struct{ s *memStore }

func (r readingRepo) Add(_ context.Context, rd domain.Reading, _ time.Time) (bool, error) {
	if err := r.s.fail("Add"); err != nil {
		return false, err
	}
	m := r.s.readings[rd.Device]
	if m == nil {
		m = map[uint64]domain.Reading{}
		r.s.readings[rd.Device] = m
	}
	if _, dup := m[rd.Seq]; dup {
		return false, nil
	}
	m[rd.Seq] = rd
	return true, nil
}

func (r readingRepo) Latest(context.Context) ([]domain.Reading, error) {
	if err := r.s.fail("Latest"); err != nil {
		return nil, err
	}
	var out []domain.Reading
	for _, m := range r.s.readings {
		var newest domain.Reading
		for _, rd := range m {
			if rd.MeasuredAt.After(newest.MeasuredAt) {
				newest = rd
			}
		}
		out = append(out, newest)
	}
	return out, nil
}

func (r readingRepo) Range(_ context.Context, id domain.DeviceID, from, to time.Time) ([]domain.Reading, error) {
	if err := r.s.fail("Range"); err != nil {
		return nil, err
	}
	var out []domain.Reading
	for _, rd := range r.s.readings[id] {
		if !rd.MeasuredAt.Before(from) && rd.MeasuredAt.Before(to) {
			out = append(out, rd)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MeasuredAt.Before(out[j].MeasuredAt) })
	return out, nil
}

type roomRepo struct{ s *memStore }

func (r roomRepo) Create(_ context.Context, room domain.Room) error {
	for _, x := range r.s.rooms {
		if x.ID == room.ID {
			return domain.ErrConflict
		}
	}
	r.s.rooms = append(r.s.rooms, room)
	return nil
}

func (r roomRepo) List(context.Context) ([]domain.Room, error) {
	if err := r.s.fail("ListRooms"); err != nil {
		return nil, err
	}
	return append([]domain.Room(nil), r.s.rooms...), nil
}

type ownerRepo struct{ s *memStore }

func (r ownerRepo) Create(_ context.Context, email, hash string) (domain.Owner, error) {
	if err := r.s.fail("CreateOwner"); err != nil {
		return domain.Owner{}, err
	}
	for _, o := range r.s.owners {
		if o.Email == email {
			return domain.Owner{}, domain.ErrConflict
		}
	}
	o := domain.Owner{ID: int64(len(r.s.owners) + 1), Email: email, PasswordHash: hash}
	r.s.owners = append(r.s.owners, o)
	return o, nil
}

func (r ownerRepo) ByEmail(_ context.Context, email string) (domain.Owner, error) {
	if err := r.s.fail("ByEmail"); err != nil {
		return domain.Owner{}, err
	}
	for _, o := range r.s.owners {
		if o.Email == email {
			return o, nil
		}
	}
	return domain.Owner{}, domain.ErrNotFound
}

type sessionRepo struct{ s *memStore }

func (r sessionRepo) Create(_ context.Context, s domain.Session) error {
	if err := r.s.fail("CreateSession"); err != nil {
		return err
	}
	r.s.sessions[s.ID] = s
	return nil
}

func (r sessionRepo) Get(_ context.Context, id string) (domain.Session, error) {
	if err := r.s.fail("GetSession"); err != nil {
		return domain.Session{}, err
	}
	s, ok := r.s.sessions[id]
	if !ok {
		return s, domain.ErrNotFound
	}
	return s, nil
}

func (r sessionRepo) Delete(_ context.Context, id string) error {
	delete(r.s.sessions, id)
	return nil
}

func (s *memStore) Enrolments() domain.EnrolmentRepository { return enrolRepo{s} }

type enrolment struct {
	hash    string
	expires time.Time
}

type enrolRepo struct{ s *memStore }

func (r enrolRepo) Set(_ context.Context, id domain.DeviceID, hash []byte, expires time.Time) error {
	r.s.enrol[id] = enrolment{string(hash), expires}
	return nil
}

func (r enrolRepo) Take(_ context.Context, id domain.DeviceID, hash []byte, now time.Time) error {
	e, ok := r.s.enrol[id]
	if !ok || e.hash != string(hash) || !now.Before(e.expires) {
		return domain.ErrUnauthorized
	}
	delete(r.s.enrol, id)
	return nil
}

type certificate struct {
	device  domain.DeviceID
	serial  string
	expires time.Time
}

func (r enrolRepo) Cancel(_ context.Context, id domain.DeviceID) error {
	delete(r.s.enrol, id)
	return nil
}

func (r enrolRepo) AddCertificate(_ context.Context, id domain.DeviceID, serial string, expires time.Time) error {
	if err := r.s.fail("AddCertificate"); err != nil {
		return err
	}
	r.s.certs = append(r.s.certs, certificate{id, serial, expires})
	return nil
}

func (r enrolRepo) Revoked(_ context.Context, now time.Time) ([]string, error) {
	if err := r.s.fail("Revoked"); err != nil {
		return nil, err
	}
	var out []string
	for _, c := range r.s.certs {
		if r.s.devices[c.device].State == domain.DeviceRevoked && c.expires.After(now) {
			out = append(out, c.serial)
		}
	}
	return out, nil
}

type pushRepo struct{ s *memStore }

func (r pushRepo) Set(_ context.Context, sessionID, token string) error {
	r.s.push[sessionID] = token
	return nil
}

func (r pushRepo) ListActive(context.Context, time.Time) ([]string, error) {
	if err := r.s.fail("ListPush"); err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Values(r.s.push)), nil
}

func (r pushRepo) Delete(_ context.Context, token string) error {
	maps.DeleteFunc(r.s.push, func(_, t string) bool { return t == token })
	return nil
}

// plainHasher stands in for Argon2id: the services only need Hash and Verify to agree.
type plainHasher struct{ err error }

func (h plainHasher) Hash(pw string) (string, error)       { return "h:" + pw, h.err }
func (h plainHasher) Verify(hash, pw string) (bool, error) { return hash == "h:"+pw, h.err }

type alertRepo struct{ s *memStore }

func (r alertRepo) Open(_ context.Context, a domain.Alert) (domain.Alert, error) {
	if err := r.s.fail("Open"); err != nil {
		return a, err
	}
	a.ID = int64(len(r.s.alerts) + 1)
	r.s.alerts = append(r.s.alerts, a)
	return a, nil
}

func (r alertRepo) Clear(_ context.Context, id domain.DeviceID, m domain.Metric, at time.Time) (domain.Alert, error) {
	if err := r.s.fail("Clear"); err != nil {
		return domain.Alert{}, err
	}
	for i, a := range r.s.alerts {
		if a.Device == id && a.Metric == m && a.IsOpen() {
			r.s.alerts[i].ClearedAt = at
			return r.s.alerts[i], nil
		}
	}
	return domain.Alert{}, errors.New("no open alert")
}

func (r alertRepo) ListOpen(context.Context) ([]domain.Alert, error) {
	if err := r.s.fail("ListOpen"); err != nil {
		return nil, err
	}
	var out []domain.Alert
	for _, a := range r.s.alerts {
		if a.IsOpen() {
			out = append(out, a)
		}
	}
	return out, nil
}

type recorder struct {
	events    []domain.Event
	notified  []domain.Event
	notifyErr error
}

func (r *recorder) Publish(e domain.Event) { r.events = append(r.events, e) }

func (r *recorder) Notify(_ context.Context, e domain.Event) error {
	r.notified = append(r.notified, e)
	return r.notifyErr
}

func (r *recorder) types() []domain.EventType {
	var out []domain.EventType
	for _, e := range r.events {
		out = append(out, e.Type)
	}
	return out
}
