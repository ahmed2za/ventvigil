package mqtt

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eclipse/paho.golang/paho"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/ahmed2za/ventvigil/backend/internal/adapter/pki"
	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

type capture chan domain.Reading

func (c capture) Handle(_ context.Context, r domain.Reading) error {
	c <- r
	return nil
}

// broker needs a Mosquitto running the config in deploy/; CI provides one.
func broker(t *testing.T) (string, *pki.Issuer) {
	t.Helper()
	raw, dir := os.Getenv("VENTVIGIL_TEST_MQTT_URL"), os.Getenv("VENTVIGIL_TEST_PKI_DIR")
	if raw == "" || dir == "" {
		t.Skip("VENTVIGIL_TEST_MQTT_URL or VENTVIGIL_TEST_PKI_DIR not set")
	}
	issuer, err := pki.Load(filepath.Join(dir, "backend"))
	if err != nil {
		t.Fatal(err)
	}
	return raw, issuer
}

// enrol gives a device the TLS config it would end up with, and the serial of
// its certificate.
func enrol(t *testing.T, issuer *pki.Issuer, id domain.DeviceID) (*tls.Config, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := issuer.Issue(id, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair([]byte(signed.Chain), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	if err != nil {
		t.Fatal(err)
	}
	cfg := issuer.TLS()
	cfg.Certificates = []tls.Certificate{cert}
	return cfg, signed.Serial
}

// dial opens one MQTT connection, without the retries of a real client.
func dial(ctx context.Context, raw string, cfg *tls.Config, clientID string) (*paho.Client, *paho.Connack, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	var conn net.Conn
	if cfg == nil {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", u.Host)
	} else {
		conn, err = (&tls.Dialer{Config: cfg}).DialContext(ctx, "tcp", u.Host)
	}
	if err != nil {
		return nil, nil, err
	}
	c := paho.NewClient(paho.ClientConfig{Conn: conn})
	ack, err := c.Connect(ctx, &paho.Connect{ClientID: clientID, KeepAlive: 30, CleanStart: true})
	return c, ack, err
}

func TestBrokerDeliversADevicesOwnReadings(t *testing.T) {
	raw, issuer := broker(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	got := make(capture, 100)
	sub := NewSubscriber(got, slog.New(slog.NewTextHandler(io.Discard, nil)),
		prometheus.NewCounterVec(prometheus.CounterOpts{Name: "r"}, []string{"result"}))
	done := make(chan error, 1)
	go func() { done <- sub.Run(ctx, Config{URL: raw, ClientID: "ventvigil-backend", TLS: issuer.TLS()}) }()

	// It asks for the backend's session, and must not get it.
	cfg, _ := enrol(t, issuer, dev)
	device, ack, err := dial(ctx, raw, cfg, "ventvigil-backend")
	if err != nil {
		t.Fatal(err)
	}
	if ack.Properties.AssignedClientID != "" && ack.Properties.AssignedClientID != string(dev) {
		t.Errorf("client id %q", ack.Properties.AssignedClientID)
	}
	publish := func(id string) byte {
		t.Helper()
		// The broker says no to a QoS 1 message in the reason code.
		resp, err := device.Publish(ctx, &paho.Publish{Topic: "devices/" + id + "/readings", QoS: 1, Payload: []byte(good)})
		if resp == nil {
			t.Fatal(err)
		}
		return resp.ReasonCode
	}
	const notAuthorized = 0x87
	if code := publish("vv-000000000001"); code != notAuthorized {
		t.Errorf("published as another device: reason %#x", code)
	}
	if ack, err := device.Subscribe(ctx, &paho.Subscribe{Subscriptions: []paho.SubscribeOptions{{Topic: "devices/#", QoS: 1}}}); err == nil && ack.Reasons[0] < 0x80 {
		// Mosquitto may grant a subscription and filter at delivery, so see
		// whether anything arrives.
		device.AddOnPublishReceived(func(paho.PublishReceived) (bool, error) {
			t.Error("a device can read readings")
			return true, nil
		})
	}

	// Publish until the subscriber, which subscribes asynchronously, sees one.
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		publish(string(dev))
		select {
		case r := <-got:
			if r.Device != dev || r.Seq != 7 {
				t.Fatalf("%+v", r)
			}
			cancel()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			return
		case <-tick.C:
		case <-ctx.Done():
			t.Fatal("no reading received")
		}
	}
}

func TestBrokerTurnsStrangersAway(t *testing.T) {
	raw, issuer := broker(t)
	dir := t.TempDir()
	if err := pki.Init(dir, nil); err != nil {
		t.Fatal(err)
	}
	stranger, err := pki.Load(filepath.Join(dir, "backend"))
	if err != nil {
		t.Fatal(err)
	}
	forged := issuer.TLS()
	forged.Certificates = stranger.TLS().Certificates
	bare := issuer.TLS()
	bare.Certificates = nil
	for name, cfg := range map[string]*tls.Config{"no TLS": nil, "no certificate": bare, "another authority": forged} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if _, _, err := dial(ctx, raw, cfg, "x"); err == nil {
			t.Errorf("%s: let in", name)
		}
		cancel()
	}
}

func TestBrokerDropsARevokedDevice(t *testing.T) {
	raw, issuer := broker(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	stolen, serial := enrol(t, issuer, "vv-000000000002")
	other, _ := enrol(t, issuer, "vv-000000000003")
	conn, _, err := dial(ctx, raw, stolen, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = issuer.PublishRevoked(nil) })
	if err := issuer.PublishRevoked([]string{serial}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-conn.Done():
	case <-ctx.Done():
		t.Fatal("the revoked device is still connected")
	}
	for {
		if c, _, err := dial(ctx, raw, other, ""); err == nil {
			_ = c.Disconnect(&paho.Disconnect{})
			break
		}
		if ctx.Err() != nil {
			t.Fatal("the broker did not come back for other devices")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if _, _, err := dial(ctx, raw, stolen, ""); err == nil {
		t.Fatal("the revoked device was let in")
	}
}

func TestRunRejectsBadURL(t *testing.T) {
	sub := NewSubscriber(capture(nil), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err := sub.Run(context.Background(), Config{URL: "://bad"}); err == nil {
		t.Fatal("bad url accepted")
	}
}
