package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/adapter/pki"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/postgres"
	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

func certificates(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := pki.Init(dir, nil); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "backend")
}

func TestBuildWithFirebaseKey(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := Config{DatabaseURL: "postgres://127.0.0.1/unused", FirebaseKey: "not a key", PKIDir: t.TempDir()}
	if _, err := Build(context.Background(), cfg, log); err == nil || !strings.Contains(err.Error(), "VENTVIGIL_PKI_DIR") {
		t.Fatalf("empty certificate directory: %v", err)
	}
	cfg.PKIDir = certificates(t)
	if _, err := Build(context.Background(), cfg, log); err == nil || !strings.Contains(err.Error(), "VENTVIGIL_FIREBASE_KEY") {
		t.Fatalf("bad key: %v", err)
	}
	cfg.FirebaseKey, cfg.ReleaseKey = "", "not a key"
	if _, err := Build(context.Background(), cfg, log); err == nil || !strings.Contains(err.Error(), "VENTVIGIL_RELEASE_KEY") {
		t.Fatalf("bad release key: %v", err)
	}
	cfg.ReleaseKey = ""
	cfg.FirebaseKey = `{"project_id":"home","client_email":"push@home.test","private_key":"pem","token_uri":"https://example.test/token"}`
	c, err := Build(context.Background(), cfg, log)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Pool.Close()
	if c.push == nil {
		t.Fatal("push stayed off")
	}
}

// TestAPIEndToEnd wires the real container to a real database and drives it
// through HTTP: sign in, register a room and a device, ingest, read back.
func TestAPIEndToEnd(t *testing.T) {
	url := os.Getenv("VENTVIGIL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("VENTVIGIL_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	c, err := Build(ctx, Config{
		DatabaseURL: url, PKIDir: certificates(t), PublishInterval: 30 * time.Second,
		OwnerEmail: "owner@example.com", OwnerPassword: "correct horse battery",
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Pool.Close()
	if err := postgres.MigrateDownAll(ctx, c.Pool); err != nil {
		t.Fatal(err)
	}
	if err := postgres.MigrateUp(ctx, c.Pool); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(c.HTTP)
	defer srv.Close()

	call := func(method, path, token, body string, want int) []byte {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, b)
		}
		return b
	}

	call("GET", "/readyz", "", "", 200)
	call("POST", "/api/v1/sessions", "", `{"email":"owner@example.com","password":"wrong password!"}`, 401)
	var session struct{ Token string }
	_ = json.Unmarshal(call("POST", "/api/v1/sessions", "", `{"email":"Owner@Example.com","password":"correct horse battery"}`, 201), &session)
	tok := session.Token

	call("POST", "/api/v1/rooms", tok, `{"id":"bedroom","name":"Bedroom"}`, 201)
	call("POST", "/api/v1/rooms", tok, `{"id":"bedroom","name":"Bedroom"}`, 409)
	call("POST", "/api/v1/devices", tok, `{"id":"vv-a1b2c3d4e5f6","room":"bedroom"}`, 201)
	call("POST", "/api/v1/devices", tok, `{"id":"vv-a1b2c3d4e5f7","room":"attic"}`, 404)

	now := time.Now().UTC().Truncate(time.Millisecond)
	r := domain.Reading{Device: "vv-a1b2c3d4e5f6", Seq: 1, MeasuredAt: now, CO2: 1250, PM25: 5, TemperatureC: 21, HumidityPct: 45}
	if err := c.Ingest.Handle(ctx, r); err != nil {
		t.Fatal(err)
	}
	body := string(call("GET", "/api/v1/overview", tok, "", 200))
	if !strings.Contains(body, `"co2":{"value":1250,"level":"poor"`) {
		t.Fatalf("overview: %s", body)
	}
	from, to := now.Add(-time.Minute).Format(time.RFC3339), now.Add(time.Minute).Format(time.RFC3339)
	if hist := string(call("GET", "/api/v1/devices/vv-a1b2c3d4e5f6/readings?from="+from+"&to="+to, tok, "", 200)); !strings.Contains(hist, `"seq":1`) {
		t.Fatalf("history: %s", hist)
	}
	call("POST", "/api/v1/devices/vv-a1b2c3d4e5f6/revoke", tok, "", 204)
	if body := string(call("GET", "/api/v1/overview", tok, "", 200)); strings.Contains(body, "vv-a1b2c3d4e5f6") {
		t.Fatalf("revoked device in the overview: %s", body)
	}
	call("POST", "/api/v1/devices/vv-a1b2c3d4e5f6/enrolment", tok, "", 409)
	call("PUT", "/api/v1/sessions/push-token", tok, `{"token":"phone"}`, 204)
	call("DELETE", "/api/v1/sessions", tok, "", 204)
	call("GET", "/api/v1/overview", tok, "", 401)
}
