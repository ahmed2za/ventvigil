// Command devsim simulates a fleet of VentVigil devices. It registers rooms
// and devices through the API, gets each device its own certificate, then
// publishes readings over MQTT using the same payload as the firmware.
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"

	"github.com/ahmed2za/ventvigil/backend/internal/adapter/mqtt"
	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

var roomNames = []string{"Living room", "Bedroom", "Kitchen", "Study", "Nursery", "Guest room", "Hallway", "Office"}

func main() {
	api := flag.String("api", "http://127.0.0.1:8080", "backend base URL")
	broker := flag.String("mqtt", "mqtts://localhost:8883", "broker URL")
	n := flag.Int("devices", 4, "number of devices (1-50)")
	interval := flag.Duration("interval", 30*time.Second, "publish interval")
	stubborn := flag.Int("stubborn", 0, "how many devices ignore firmware updates")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if *n < 1 || *n > 50 {
		log.Error("devices must be between 1 and 50")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, log, *api, *broker, *n, *interval, *stubborn); err != nil && !errors.Is(err, context.Canceled) {
		log.Error("devsim stopped", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger, api, broker string, n int, interval time.Duration, stubborn int) error {
	token, err := signIn(ctx, api, os.Getenv("VENTVIGIL_OWNER_EMAIL"), os.Getenv("VENTVIGIL_OWNER_PASSWORD"))
	if err != nil {
		return err
	}
	ids := make([]domain.DeviceID, n)
	for i := range n {
		roomID := fmt.Sprintf("room-%02d", i+1)
		name := roomNames[i%len(roomNames)]
		if i >= len(roomNames) {
			name = fmt.Sprintf("%s %d", name, i/len(roomNames)+1)
		}
		ids[i] = domain.DeviceID(fmt.Sprintf("vv-%012x", i+1))
		if err := post(ctx, api, token, "/api/v1/rooms", map[string]string{"id": roomID, "name": name}); err != nil {
			return err
		}
		if err := post(ctx, api, token, "/api/v1/devices", map[string]string{"id": string(ids[i]), "room": roomID}); err != nil {
			return err
		}
	}
	u, err := url.Parse(broker)
	if err != nil {
		return err
	}
	conns := make([]*autopaho.ConnectionManager, n)
	for i, id := range ids {
		conns[i], err = connect(ctx, api, token, u, id)
		if errors.Is(err, domain.ErrDeviceRevoked) {
			log.Warn("device is revoked, leaving it out", "device", id)
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
	}
	log.Info("simulating", "devices", n, "interval", interval.String())
	var wg sync.WaitGroup
	for i, id := range ids {
		if conns[i] == nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			simulate(ctx, log, conns[i], api, id, newRoom(uint64(i+1)), interval, i < stubborn)
		}()
	}
	wg.Wait()
	return ctx.Err()
}

// connect enrols the device as new hardware would: it makes its own key and
// sends only a signing request. The key lives as long as the simulator does.
func connect(ctx context.Context, api, token string, broker *url.URL, id domain.DeviceID) (*autopaho.ConnectionManager, error) {
	path := "/api/v1/devices/" + string(id)
	var enrolment struct{ Code string }
	if err := create(ctx, api+path+"/enrolment", token, nil, &enrolment); err != nil {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return nil, err
	}
	var signed struct{ Certificate, CA string }
	err = create(ctx, api+path+"/certificate", "", map[string]string{
		"code": enrolment.Code,
		"csr":  string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr})),
	}, &signed)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	cert, err := tls.X509KeyPair([]byte(signed.Certificate), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(signed.CA)) {
		return nil, errors.New("no CA certificate in the answer")
	}
	cm, err := autopaho.NewConnection(ctx, autopaho.ClientConfig{
		ServerUrls: []*url.URL{broker}, KeepAlive: 30, ReconnectBackoff: autopaho.NewConstantBackoff(2 * time.Second),
		TlsCfg:       &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, Certificates: []tls.Certificate{cert}},
		ClientConfig: paho.ClientConfig{ClientID: string(id)},
	})
	if err != nil {
		return nil, err
	}
	return cm, cm.AwaitConnection(ctx)
}

func simulate(ctx context.Context, log *slog.Logger, cm *autopaho.ConnectionManager, api string, id domain.DeviceID, r *room, interval time.Duration, stubborn bool) {
	version := "1.0.0-sim"
	// Seeding seq from the clock keeps it increasing across simulator restarts.
	seq := uint64(time.Now().Unix()) //nolint:gosec // positive for centuries
	started := time.Now()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		if v := offer(ctx, api, id); v != "" && !stubborn {
			log.Info("updated", "device", id, "version", v)
			version = v
		}
		at := time.Now().UTC()
		co2, pm25, temp, rh := r.step(interval, at)
		seq++
		body, _ := mqtt.Encode(domain.Reading{
			Device: id, Seq: seq, MeasuredAt: at, CO2: co2, PM25: pm25, TemperatureC: temp, HumidityPct: rh,
			WarmingUp: time.Since(started) < interval, // the first reading after "power-on"
			Health: domain.Health{FirmwareVersion: version, UptimeS: uint32(time.Since(started).Seconds()),
				FreeHeapBytes: 180_000, RSSI: -55, ResetReason: "poweron"},
		})
		if _, err := cm.Publish(ctx, &paho.Publish{Topic: "devices/" + string(id) + "/readings", QoS: 1, Payload: body}); err != nil && ctx.Err() == nil {
			log.Warn("publish failed", "device", id, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func signIn(ctx context.Context, api, email, password string) (string, error) {
	if email == "" || password == "" {
		return "", errors.New("set VENTVIGIL_OWNER_EMAIL and VENTVIGIL_OWNER_PASSWORD")
	}
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	// The backend may still be starting: retry for up to a minute.
	for attempt := 0; ; attempt++ {
		resp, err := request(ctx, "POST", api+"/api/v1/sessions", "", b)
		if err == nil && resp.StatusCode == http.StatusCreated {
			defer resp.Body.Close()
			var out struct{ Token string }
			return out.Token, json.NewDecoder(resp.Body).Decode(&out)
		}
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				return "", errors.New("sign-in rejected: check the owner credentials")
			}
		}
		if attempt == 30 {
			return "", fmt.Errorf("backend not reachable at %s", api)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// post creates a resource; 409 means it exists from an earlier run, which is fine.
func post(ctx context.Context, api, token, path string, v any) error {
	b, _ := json.Marshal(v)
	resp, err := request(ctx, "POST", api+path, token, b)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusConflict {
		return fmt.Errorf("POST %s: %s", path, resp.Status)
	}
	return nil
}

// offer asks for a firmware update and returns its version, or "".
func offer(ctx context.Context, api string, id domain.DeviceID) string {
	resp, err := request(ctx, "GET", api+"/api/v1/devices/"+string(id)+"/update", "", nil)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var out struct{ Version string }
	if resp.StatusCode == http.StatusOK {
		_ = json.NewDecoder(resp.Body).Decode(&out)
	}
	return out.Version
}

// create posts v and reads the answer into out.
func create(ctx context.Context, url, token string, v, out any) error {
	b, _ := json.Marshal(v)
	resp, err := request(ctx, "POST", url, token, b)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return domain.ErrDeviceRevoked
	}
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("POST %s: %s", url, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func request(ctx context.Context, method, url, token string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return http.DefaultClient.Do(req)
}
