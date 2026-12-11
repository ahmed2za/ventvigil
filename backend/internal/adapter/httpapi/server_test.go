package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/ahmed2za/ventvigil/backend/internal/adapter/metrics"
	"github.com/ahmed2za/ventvigil/backend/internal/domain"
	"github.com/ahmed2za/ventvigil/backend/internal/service"
)

const (
	token = "good-token"
	dev   = domain.DeviceID("vv-a1b2c3d4e5f6")
)

var t0 = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

type fakeSessions struct {
	signInErr error
	client    string
}

func (f *fakeSessions) SignIn(_ context.Context, email, password, client string) (string, time.Time, error) {
	f.client = client
	if f.signInErr != nil {
		return "", time.Time{}, f.signInErr
	}
	return token, t0, nil
}

func (f *fakeSessions) Authenticate(_ context.Context, t string) (int64, error) {
	if t != token {
		return 0, domain.ErrUnauthorized
	}
	return 1, nil
}

func (f *fakeSessions) SignOut(context.Context, string) error { return nil }

func (f *fakeSessions) RegisterPush(_ context.Context, _, pushToken string) error {
	if pushToken != "phone" {
		return domain.ErrInvalidPushToken
	}
	return nil
}

type fakeCatalog struct{ err error }

func (f fakeCatalog) CreateRoom(_ context.Context, id, name string) (domain.Room, error) {
	return domain.Room{ID: id, Name: name}, f.err
}

func (f fakeCatalog) CreateDevice(_ context.Context, id, room string) (domain.Device, error) {
	return domain.Device{ID: domain.DeviceID(id), RoomID: room, State: domain.DeviceActive}, f.err
}

func (f fakeCatalog) Overview(context.Context) (service.Overview, error) {
	r := domain.Reading{Device: dev, Seq: 3, MeasuredAt: t0, CO2: 1250, PM25: 4, TemperatureC: 21, HumidityPct: 40}
	return service.Overview{
		Rooms: []domain.Room{{ID: "bedroom", Name: "Bedroom"}},
		Devices: []service.DeviceView{
			{Device: domain.Device{ID: dev, RoomID: "bedroom", State: domain.DeviceActive, LastSeen: t0}, Latest: &r},
			{Device: domain.Device{ID: "vv-000000000000", RoomID: "bedroom", State: domain.DeviceActive}},
		},
		Alerts: []domain.Alert{{ID: 1, Device: dev, Metric: domain.CO2, Value: 1250, OpenedAt: t0}},
	}, f.err
}

func (f fakeCatalog) History(_ context.Context, id string, from, to time.Time) ([]domain.Reading, error) {
	return []domain.Reading{{Device: domain.DeviceID(id), Seq: 1, MeasuredAt: from, CO2: 500}}, f.err
}

type fakeEnrolment struct{}

func (fakeEnrolment) Start(_ context.Context, id string) (string, time.Time, error) {
	if id != string(dev) {
		return "", time.Time{}, domain.ErrUnknownDevice
	}
	return "code", t0, nil
}

func (fakeEnrolment) Complete(_ context.Context, _, code string, csr []byte) (domain.Certificate, error) {
	if code != "code" {
		return domain.Certificate{}, domain.ErrUnauthorized
	}
	return domain.Certificate{Chain: "signed " + string(csr), Root: "root"}, nil
}

func (fakeEnrolment) Revoke(_ context.Context, id string) error {
	if id != string(dev) {
		return domain.ErrUnknownDevice
	}
	return nil
}

type fakeUpdates struct{}

var (
	aRelease = domain.Release{Version: "1.1.0", SHA256: "abc", Size: 5, UploadedAt: t0}
	aRollout = domain.Rollout{Version: "1.1.0", Percent: 10, State: domain.RolloutRunning, StartedAt: t0,
		Devices: []domain.RolloutDevice{{Device: dev, Outcome: domain.UpdatePending}}}
)

func (fakeUpdates) Upload(_ context.Context, image []byte) (domain.Release, error) {
	if len(image) < maxBody {
		return domain.Release{}, domain.ErrInvalidImage
	}
	return aRelease, nil
}

func (fakeUpdates) Releases(context.Context) ([]domain.Release, error) {
	return []domain.Release{aRelease}, nil
}

func (fakeUpdates) Image(_ context.Context, sha string) ([]byte, error) {
	if sha != "abc" {
		return nil, domain.ErrNotFound
	}
	return []byte("image"), nil
}

func (fakeUpdates) Rollout(context.Context) (domain.Rollout, error) { return aRollout, nil }
func (fakeUpdates) Advance(context.Context) (domain.Rollout, error) { return aRollout, nil }
func (fakeUpdates) Halt(context.Context) (domain.Rollout, error)    { return aRollout, nil }

func (fakeUpdates) Start(_ context.Context, version string, _ int) (domain.Rollout, error) {
	if version != "1.1.0" {
		return domain.Rollout{}, domain.ErrRolloutNotReady
	}
	return aRollout, nil
}

func (fakeUpdates) Offer(_ context.Context, id string) (domain.Release, error) {
	switch id {
	case "bad":
		return domain.Release{}, domain.ErrInvalidDeviceID
	case string(dev):
		return aRelease, nil
	}
	return domain.Release{}, domain.ErrNotFound
}

type pinger struct{ err error }

func (p pinger) Ping(context.Context) error { return p.err }

type env struct {
	h        http.Handler
	sessions *fakeSessions
	hub      *Hub
}

func newEnv(t *testing.T, catErr, readyErr error) env {
	t.Helper()
	m := metrics.New()
	s := &fakeSessions{}
	hub := NewHub(m.LiveClients)
	h := New(Deps{Sessions: s, Catalog: fakeCatalog{catErr}, Enrolment: fakeEnrolment{}, Updates: fakeUpdates{}, Hub: hub, Ready: []Pinger{pinger{readyErr}},
		Metrics: m, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), TrustProxy: true})
	return env{h, s, hub}
}

func (e env) do(method, path, body string, auth bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if auth {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func TestOperationalEndpoints(t *testing.T) {
	e := newEnv(t, nil, nil)
	if rec := e.do("GET", "/healthz", "", false); rec.Code != 200 {
		t.Fatalf("healthz %d", rec.Code)
	}
	if rec := e.do("GET", "/readyz", "", false); rec.Code != 200 {
		t.Fatalf("readyz %d", rec.Code)
	}
	e.do("GET", "/nope", "", false)
	rec := e.do("GET", "/metrics", "", false)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `ventvigil_http_request_duration_seconds_count{code="200",route="GET /healthz"}`) {
		t.Fatalf("metrics missing route label:\n%s", rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security header missing")
	}
	if rec := newEnv(t, nil, errors.New("db down")).do("GET", "/readyz", "", false); rec.Code != 503 {
		t.Fatalf("readyz when down %d", rec.Code)
	}
}

func TestSignIn(t *testing.T) {
	e := newEnv(t, nil, nil)
	req := httptest.NewRequest("POST", "/api/v1/sessions", strings.NewReader(`{"email":"a@b.co","password":"x"}`))
	req.Header.Set("X-Forwarded-For", "6.6.6.6, 10.0.0.9")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), token) || e.sessions.client != "10.0.0.9" {
		t.Fatalf("%d %s client=%s", rec.Code, rec.Body, e.sessions.client)
	}
	for body, want := range map[string]int{`{`: 400, `{"email":"a","extra":1}`: 400, `{"email":"` + strings.Repeat("a", maxBody) + `"}`: 400} {
		if rec := e.do("POST", "/api/v1/sessions", body, false); rec.Code != want {
			t.Errorf("body %.20q: %d", body, rec.Code)
		}
	}
	e.sessions.signInErr = domain.ErrRateLimited
	if rec := e.do("POST", "/api/v1/sessions", `{"email":"a","password":"b"}`, false); rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("rate limit: %d", rec.Code)
	}
}

func TestAuthRequired(t *testing.T) {
	e := newEnv(t, nil, nil)
	for _, path := range []string{"/api/v1/overview", "/api/v1/devices/" + string(dev) + "/readings"} {
		if rec := e.do("GET", path, "", false); rec.Code != 401 {
			t.Errorf("%s without token: %d", path, rec.Code)
		}
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer wrong")
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		if rec.Code != 401 || strings.Contains(rec.Body.String(), "unauthorized") {
			t.Errorf("%s bad token: %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec := e.do("DELETE", "/api/v1/sessions", "", true); rec.Code != 204 {
		t.Fatalf("sign out %d", rec.Code)
	}
}

func TestRegisterPush(t *testing.T) {
	e := newEnv(t, nil, nil)
	for body, want := range map[string]int{`{"token":"phone"}`: 204, `{"token":""}`: 400, `nope`: 400} {
		if rec := e.do("PUT", "/api/v1/sessions/push-token", body, true); rec.Code != want {
			t.Errorf("%s: %d", body, rec.Code)
		}
	}
	if rec := e.do("PUT", "/api/v1/sessions/push-token", `{"token":"phone"}`, false); rec.Code != 401 {
		t.Errorf("without a session: %d", rec.Code)
	}
}

func TestOverviewJSON(t *testing.T) {
	rec := newEnv(t, nil, nil).do("GET", "/api/v1/overview", "", true)
	if rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	var got overviewJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	co2 := got.Devices[0].Latest.Values[domain.CO2]
	if co2.Value != 1250 || co2.Level != "poor" || got.Devices[1].Latest != nil || got.Devices[1].LastSeen != nil {
		t.Fatalf("%+v", got)
	}
	if len(got.Alerts) != 1 || got.Alerts[0].ClearedAt != nil {
		t.Fatalf("alerts %+v", got.Alerts)
	}
}

func TestHistory(t *testing.T) {
	e := newEnv(t, nil, nil)
	path := "/api/v1/devices/" + string(dev) + "/readings?from=2026-12-08T00:00:00Z&to=2026-12-08T12:00:00Z"
	if rec := e.do("GET", path, "", true); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"seq":1`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.do("GET", "/api/v1/devices/x/readings?from=yesterday", "", true); rec.Code != 400 {
		t.Fatalf("bad time %d", rec.Code)
	}
}

func TestCreate(t *testing.T) {
	e := newEnv(t, nil, nil)
	if rec := e.do("POST", "/api/v1/rooms", `{"id":"bedroom","name":"Bedroom"}`, true); rec.Code != 201 {
		t.Fatalf("room %d", rec.Code)
	}
	if rec := e.do("POST", "/api/v1/devices", `{"id":"vv-a1b2c3d4e5f6","room":"bedroom"}`, true); rec.Code != 201 {
		t.Fatalf("device %d", rec.Code)
	}
	if rec := e.do("POST", "/api/v1/rooms", `nope`, true); rec.Code != 400 {
		t.Fatalf("bad room body %d", rec.Code)
	}
	if rec := e.do("POST", "/api/v1/devices", `nope`, true); rec.Code != 400 {
		t.Fatalf("bad device body %d", rec.Code)
	}
}

func TestEnrolment(t *testing.T) {
	e := newEnv(t, nil, nil)
	path := "/api/v1/devices/" + string(dev)
	if rec := e.do("POST", path+"/enrolment", "", true); rec.Code != 201 || !strings.Contains(rec.Body.String(), `"code":"code"`) {
		t.Errorf("start: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("POST", path+"/enrolment", "", false); rec.Code != 401 {
		t.Errorf("start without a session: %d", rec.Code)
	}
	if rec := e.do("POST", "/api/v1/devices/vv-ffffffffffff/enrolment", "", true); rec.Code != 404 {
		t.Errorf("unknown device: %d", rec.Code)
	}
	if rec := e.do("POST", path+"/revoke", "", true); rec.Code != 204 {
		t.Errorf("revoke: %d", rec.Code)
	}
	if rec := e.do("POST", path+"/revoke", "", false); rec.Code != 401 {
		t.Errorf("revoke without a session: %d", rec.Code)
	}
	if rec := e.do("POST", "/api/v1/devices/vv-ffffffffffff/revoke", "", true); rec.Code != 404 {
		t.Errorf("revoke an unknown device: %d", rec.Code)
	}
	rec := e.do("POST", path+"/certificate", `{"code":"code","csr":"me"}`, false)
	if rec.Code != 201 || strings.TrimSpace(rec.Body.String()) != `{"ca":"root","certificate":"signed me"}` {
		t.Errorf("certificate: %d %s", rec.Code, rec.Body)
	}
	for body, want := range map[string]int{`{"code":"guess","csr":"me"}`: 401, `nope`: 400} {
		if rec := e.do("POST", path+"/certificate", body, false); rec.Code != want {
			t.Errorf("%s: %d", body, rec.Code)
		}
	}
}

func TestUpdates(t *testing.T) {
	e := newEnv(t, nil, nil)
	image := strings.Repeat("x", maxBody+1) // larger than any other body may be
	const rollout = `{"version":"1.1.0","percent":10,"budget":0,"state":"running","started_at":`
	for _, c := range []struct {
		method, path, body string
		auth               bool
		status             int
		want               string
	}{
		{"POST", "/api/v1/firmware", image, true, 201, `"sha256":"abc"`},
		{"POST", "/api/v1/firmware", "x", true, 400, "invalid firmware image"},
		{"POST", "/api/v1/firmware", strings.Repeat("x", maxImage+1), true, 400, "too large"},
		{"POST", "/api/v1/firmware", image, false, 401, ""},
		{"GET", "/api/v1/firmware", "", true, 200, `{"releases":[{"version":"1.1.0"`},
		{"GET", "/api/v1/firmware", "", false, 401, ""},
		{"GET", "/api/v1/firmware/abc", "", false, 200, "image"},
		{"GET", "/api/v1/firmware/def", "", false, 404, ""},
		{"GET", "/api/v1/devices/" + string(dev) + "/update", "", false, 200, `{"path":"/api/v1/firmware/abc","version":"1.1.0"}`},
		{"GET", "/api/v1/devices/vv-ffffffffffff/update", "", false, 204, ""},
		{"GET", "/api/v1/devices/bad/update", "", false, 400, ""},
		{"GET", "/api/v1/rollout", "", true, 200, rollout},
		{"GET", "/api/v1/rollout", "", false, 401, ""},
		{"POST", "/api/v1/rollout", `{"version":"1.1.0","budget":1}`, true, 201, `"devices":[{"device":"` + string(dev) + `","outcome":"pending"}]`},
		{"POST", "/api/v1/rollout", `{"version":"2.0.0"}`, true, 409, ""},
		{"POST", "/api/v1/rollout", `nope`, true, 400, ""},
		{"POST", "/api/v1/rollout", `{}`, false, 401, ""},
		{"POST", "/api/v1/rollout/advance", "", true, 200, rollout},
		{"POST", "/api/v1/rollout/advance", "", false, 401, ""},
		{"POST", "/api/v1/rollout/halt", "", true, 200, rollout},
		{"POST", "/api/v1/rollout/halt", "", false, 401, ""},
	} {
		rec := e.do(c.method, c.path, c.body, c.auth)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s %s (auth %v): %d %.200s", c.method, c.path, c.auth, rec.Code, rec.Body)
		}
	}
}

func TestErrorMapping(t *testing.T) {
	cases := map[error]int{
		domain.ErrInvalidRoom:          400,
		domain.ErrInvalidCSR:           400,
		domain.ErrDeviceRevoked:        409,
		domain.ErrInvalidImage:         400,
		domain.ErrInvalidRollout:       400,
		domain.ErrRolloutNotReady:      409,
		domain.ErrUpdatesOff:           409,
		domain.ErrInvalidRange:         400,
		domain.ErrNotFound:             404,
		domain.ErrUnknownDevice:        404,
		domain.ErrConflict:             409,
		errors.New("connection reset"): 500,
	}
	for err, want := range cases {
		e := newEnv(t, err, nil)
		rec := e.do("POST", "/api/v1/rooms", `{"id":"a","name":"b"}`, true)
		if rec.Code != want {
			t.Errorf("%v: got %d want %d", err, rec.Code, want)
		}
		if want == 500 && strings.Contains(rec.Body.String(), "connection reset") {
			t.Error("internal error leaked")
		}
		for _, path := range []string{"/api/v1/overview", "/api/v1/devices/x/readings?from=2026-12-08T00:00:00Z&to=2026-12-08T01:00:00Z"} {
			if rec := e.do("GET", path, "", true); rec.Code != want {
				t.Errorf("%s %v: %d", path, err, rec.Code)
			}
		}
		if rec := e.do("POST", "/api/v1/devices", `{"id":"a","room":"b"}`, true); rec.Code != want {
			t.Errorf("device %v: %d", err, rec.Code)
		}
	}
}

func TestPanicIsRecovered(t *testing.T) {
	m := metrics.New()
	h := New(Deps{Sessions: &fakeSessions{}, Catalog: nil, Hub: NewHub(m.LiveClients), Metrics: m,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/overview", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	h.ServeHTTP(rec, req) // nil Catalog panics
	if rec.Code != 500 {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestClientIPWithoutProxy(t *testing.T) {
	a := api{Deps{}}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.1:5555"
	r.Header.Set("X-Forwarded-For", "6.6.6.6")
	if got := a.clientIP(r); got != "192.0.2.1" {
		t.Fatalf("spoofable: %s", got)
	}
	r.RemoteAddr = "pipe"
	if got := a.clientIP(r); got != "pipe" {
		t.Fatalf("got %s", got)
	}
}

func TestEventsWebSocket(t *testing.T) {
	e := newEnv(t, nil, nil)
	srv := httptest.NewServer(e.h)
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/events"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{subprotocol, "bearer.wrong"}}); err == nil || resp.StatusCode != 401 {
		t.Fatalf("bad token accepted: %v", err)
	}
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{Subprotocols: []string{subprotocol, bearerPrefix + token}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if conn.Subprotocol() != subprotocol {
		t.Fatalf("subprotocol %q", conn.Subprotocol())
	}
	// The hub registers the client asynchronously after the handshake.
	for e.hub.count() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	r := domain.Reading{Device: dev, Seq: 9, MeasuredAt: t0, CO2: 700, TemperatureC: 21, HumidityPct: 40}
	e.hub.Publish(domain.Event{Type: domain.EventReading, Reading: &r})
	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ev eventJSON
	if err := json.Unmarshal(msg, &ev); err != nil || ev.Type != domain.EventReading || ev.Reading.Seq != 9 || ev.Alert != nil {
		t.Fatalf("%s %v", msg, err)
	}
	conn.Close(websocket.StatusNormalClosure, "")
	for e.hub.count() != 0 {
		time.Sleep(10 * time.Millisecond)
	}
}

func TestEventsRequiresSubprotocol(t *testing.T) {
	e := newEnv(t, nil, nil)
	srv := httptest.NewServer(e.h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Only the bearer entry: the server cannot agree on ventvigil.v1.
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/api/v1/events",
		&websocket.DialOptions{Subprotocols: []string{bearerPrefix + token}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("got %v", err)
	}
}

func TestHubDropsSlowClient(t *testing.T) {
	hub := NewHub(metrics.New().LiveClients)
	ch := hub.subscribe()
	a := domain.Alert{ID: 1, Device: dev, Metric: domain.CO2, OpenedAt: t0, ClearedAt: t0.Add(time.Minute)}
	for range clientBuffer + 1 {
		hub.Publish(domain.Event{Type: domain.EventAlertCleared, Alert: &a})
	}
	n := 0
	for range ch {
		n++
	}
	if n != clientBuffer || hub.count() != 0 {
		t.Fatalf("buffered %d, clients %d", n, hub.count())
	}
	hub.unsubscribe(ch) // already removed: must not double-close
}
