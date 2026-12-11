// Package httpapi serves the REST API, the live event stream and the
// operational endpoints.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/ahmed2za/ventvigil/backend/internal/adapter/metrics"
	"github.com/ahmed2za/ventvigil/backend/internal/domain"
	"github.com/ahmed2za/ventvigil/backend/internal/service"
)

type Sessions interface {
	SignIn(ctx context.Context, email, password, client string) (string, time.Time, error)
	Authenticate(ctx context.Context, token string) (int64, error)
	SignOut(ctx context.Context, token string) error
	RegisterPush(ctx context.Context, token, pushToken string) error
}

type Catalog interface {
	CreateRoom(ctx context.Context, id, name string) (domain.Room, error)
	CreateDevice(ctx context.Context, id, roomID string) (domain.Device, error)
	Overview(ctx context.Context) (service.Overview, error)
	History(ctx context.Context, id string, from, to time.Time) ([]domain.Reading, error)
}

type Enrolment interface {
	Start(ctx context.Context, id string) (string, time.Time, error)
	Complete(ctx context.Context, id, code string, csr []byte) (domain.Certificate, error)
	Revoke(ctx context.Context, id string) error
}

type Updates interface {
	Upload(ctx context.Context, image []byte) (domain.Release, error)
	Releases(ctx context.Context) ([]domain.Release, error)
	Image(ctx context.Context, sha256 string) ([]byte, error)
	Rollout(ctx context.Context) (domain.Rollout, error)
	Start(ctx context.Context, version string, budget int) (domain.Rollout, error)
	Advance(ctx context.Context) (domain.Rollout, error)
	Halt(ctx context.Context) (domain.Rollout, error)
	Offer(ctx context.Context, id string) (domain.Release, error)
}

type Pinger interface {
	Ping(ctx context.Context) error
}

type Deps struct {
	Sessions  Sessions
	Catalog   Catalog
	Enrolment Enrolment
	Updates   Updates
	Hub       *Hub
	Ready     []Pinger
	Metrics   *metrics.Metrics
	Log       *slog.Logger
	// TrustProxy takes the client address from the last X-Forwarded-For hop.
	// Enable it only behind the bundled reverse proxy.
	TrustProxy bool
}

const (
	maxBody      = 16 << 10
	subprotocol  = "ventvigil.v1"
	bearerPrefix = "bearer."
	firmwarePath = "/api/v1/firmware"
)

type api struct{ Deps }

func New(d Deps) http.Handler {
	a := api{d}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", a.ready)
	mux.Handle("GET /metrics", promhttp.HandlerFor(d.Metrics.Registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("POST /api/v1/sessions", a.signIn)
	mux.HandleFunc("DELETE /api/v1/sessions", a.auth(a.signOut))
	mux.HandleFunc("PUT /api/v1/sessions/push-token", a.auth(a.registerPush))
	mux.HandleFunc("GET /api/v1/overview", a.auth(a.overview))
	mux.HandleFunc("GET /api/v1/devices/{id}/readings", a.auth(a.history))
	mux.HandleFunc("POST /api/v1/rooms", a.auth(a.createRoom))
	mux.HandleFunc("POST /api/v1/devices", a.auth(a.createDevice))
	mux.HandleFunc("POST /api/v1/devices/{id}/enrolment", a.auth(a.startEnrolment))
	mux.HandleFunc("POST /api/v1/devices/{id}/certificate", a.certificate)
	mux.HandleFunc("POST /api/v1/devices/{id}/revoke", a.auth(a.revoke))
	mux.HandleFunc("GET /api/v1/devices/{id}/update", a.offer)
	mux.HandleFunc("POST "+firmwarePath, a.auth(a.uploadFirmware))
	mux.HandleFunc("GET "+firmwarePath, a.auth(a.listFirmware))
	mux.HandleFunc("GET "+firmwarePath+"/{sha256}", a.firmware)
	mux.HandleFunc("GET /api/v1/rollout", a.auth(a.rollout))
	mux.HandleFunc("POST /api/v1/rollout", a.auth(a.startRollout))
	mux.HandleFunc("POST /api/v1/rollout/advance", a.auth(a.advanceRollout))
	mux.HandleFunc("POST /api/v1/rollout/halt", a.auth(a.haltRollout))
	mux.HandleFunc("GET /api/v1/events", a.events)
	return a.observe(mux)
}

// observe adds security headers, a panic guard, a JSON access log and latency metrics.
func (a api) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		defer func() {
			if p := recover(); p != nil {
				a.Log.Error("panic", "path", r.URL.Path, "panic", p)
				if !rec.wrote {
					writeError(rec, 500, "internal error")
				}
			}
			route := r.Pattern
			if route == "" {
				route = "unmatched"
			}
			a.Metrics.HTTPDuration.WithLabelValues(route, strconv.Itoa(rec.status)).Observe(time.Since(start).Seconds())
			if r.URL.Path != "/healthz" && r.URL.Path != "/metrics" {
				a.Log.Info("http", "method", r.Method, "route", route, "status", rec.status, "duration_ms", time.Since(start).Milliseconds())
			}
		}()
		limit := int64(maxBody)
		if r.URL.Path == firmwarePath {
			limit = maxImage
		}
		r.Body = http.MaxBytesReader(rec, r.Body, limit)
		next.ServeHTTP(rec, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status, s.wrote = code, true
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets the WebSocket upgrade reach the underlying Hijacker.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (a api) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	for _, p := range a.Ready {
		if err := p.Ping(ctx); err != nil {
			a.Log.Warn("not ready", "err", err)
			writeError(w, 503, "not ready")
			return
		}
	}
	writeJSON(w, 200, map[string]string{"status": "ready"})
}

func (a api) auth(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			writeError(w, 401, "sign in required")
			return
		}
		if _, err := a.Sessions.Authenticate(r.Context(), token); err != nil {
			a.fail(w, err)
			return
		}
		next(w, r, token)
	}
}

func (a api) signIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	token, exp, err := a.Sessions.SignIn(r.Context(), body.Email, body.Password, a.clientIP(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"token": token, "expires_at": exp})
}

func (a api) signOut(w http.ResponseWriter, r *http.Request, token string) {
	if err := a.Sessions.SignOut(r.Context(), token); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a api) registerPush(w http.ResponseWriter, r *http.Request, token string) {
	var body struct {
		Token string `json:"token"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	if err := a.Sessions.RegisterPush(r.Context(), token, body.Token); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a api) overview(w http.ResponseWriter, r *http.Request, _ string) {
	o, err := a.Catalog.Overview(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 200, toOverview(o))
}

func (a api) history(w http.ResponseWriter, r *http.Request, _ string) {
	q := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, q.Get("from"))
	to, err2 := time.Parse(time.RFC3339, q.Get("to"))
	if err1 != nil || err2 != nil {
		writeError(w, 400, "from and to must be RFC 3339 timestamps")
		return
	}
	readings, err := a.Catalog.History(r.Context(), r.PathValue("id"), from, to)
	if err != nil {
		a.fail(w, err)
		return
	}
	out := make([]readingJSON, 0, len(readings))
	for _, rd := range readings {
		out = append(out, toReading(rd))
	}
	writeJSON(w, 200, map[string]any{"readings": out})
}

func (a api) createRoom(w http.ResponseWriter, r *http.Request, _ string) {
	var body roomJSON
	if !a.decode(w, r, &body) {
		return
	}
	room, err := a.Catalog.CreateRoom(r.Context(), body.ID, body.Name)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 201, roomJSON(room))
}

func (a api) createDevice(w http.ResponseWriter, r *http.Request, _ string) {
	var body struct {
		ID   string `json:"id"`
		Room string `json:"room"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	d, err := a.Catalog.CreateDevice(r.Context(), body.ID, body.Room)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": string(d.ID), "room": d.RoomID, "state": string(d.State)})
}

func (a api) startEnrolment(w http.ResponseWriter, r *http.Request, _ string) {
	code, expires, err := a.Enrolment.Start(r.Context(), r.PathValue("id"))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"code": code, "expires_at": expires})
}

func (a api) revoke(w http.ResponseWriter, r *http.Request, _ string) {
	if err := a.Enrolment.Revoke(r.Context(), r.PathValue("id")); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(204)
}

// certificate is called by the device, which has no session: the one-time
// code is what lets it in.
func (a api) certificate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code string `json:"code"`
		CSR  string `json:"csr"`
	}
	if !a.decode(w, r, &body) {
		return
	}
	cert, err := a.Enrolment.Complete(r.Context(), r.PathValue("id"), body.Code, []byte(body.CSR))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"certificate": cert.Chain, "ca": cert.Root})
}

// events streams live events over WebSocket. Browsers cannot set headers on
// a WebSocket, so the token rides in a subprotocol ("bearer.<token>") and
// never appears in a URL or an access log.
func (a api) events(w http.ResponseWriter, r *http.Request) {
	var token string
	for _, h := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, p := range strings.Split(h, ",") {
			if t, ok := strings.CutPrefix(strings.TrimSpace(p), bearerPrefix); ok {
				token = t
			}
		}
	}
	if _, err := a.Sessions.Authenticate(r.Context(), token); err != nil {
		a.fail(w, err)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{subprotocol}})
	if err != nil {
		return // Accept has already written the response
	}
	defer conn.CloseNow()
	if conn.Subprotocol() != subprotocol {
		_ = conn.Close(websocket.StatusPolicyViolation, "subprotocol "+subprotocol+" required")
		return
	}
	ctx := conn.CloseRead(r.Context())
	ch := a.Hub.subscribe()
	defer a.Hub.unsubscribe(ch)
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case msg, ok := <-ch:
			if !ok {
				_ = conn.Close(websocket.StatusTryAgainLater, "too slow")
				return
			}
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (a api) clientIP(r *http.Request) string {
	if a.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			hops := strings.Split(xff, ",")
			return strings.TrimSpace(hops[len(hops)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a api) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, 400, "malformed JSON body")
		return false
	}
	return true
}

// fail maps domain errors to HTTP statuses. Unexpected errors are logged and
// hidden behind a generic message.
func (a api) fail(w http.ResponseWriter, err error) {
	status := 500
	switch {
	case errors.Is(err, domain.ErrInvalidDeviceID), errors.Is(err, domain.ErrInvalidRoom),
		errors.Is(err, domain.ErrInvalidRange), errors.Is(err, domain.ErrInvalidOwner),
		errors.Is(err, domain.ErrInvalidPushToken), errors.Is(err, domain.ErrInvalidCSR),
		errors.Is(err, domain.ErrInvalidImage), errors.Is(err, domain.ErrInvalidRollout):
		status = 400
	case errors.Is(err, domain.ErrUnauthorized):
		status = 401
	case errors.Is(err, domain.ErrNotFound), errors.Is(err, domain.ErrUnknownDevice):
		status = 404
	case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrDeviceRevoked),
		errors.Is(err, domain.ErrRolloutNotReady), errors.Is(err, domain.ErrUpdatesOff):
		status = 409
	case errors.Is(err, domain.ErrRateLimited):
		w.Header().Set("Retry-After", "900")
		status = 429
	}
	msg := err.Error()
	if status == 500 {
		a.Log.Error("request failed", "err", err)
		msg = "internal error"
	}
	if status == 401 {
		msg = "invalid or expired credentials"
	}
	writeError(w, status, msg)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
