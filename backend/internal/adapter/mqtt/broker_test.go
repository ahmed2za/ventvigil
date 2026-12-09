package mqtt

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

type capture chan domain.Reading

func (c capture) Handle(_ context.Context, r domain.Reading) error {
	c <- r
	return nil
}

// TestRunAgainstBroker needs a real Mosquitto; CI provides one.
func TestRunAgainstBroker(t *testing.T) {
	raw := os.Getenv("VENTVIGIL_TEST_MQTT_URL")
	if raw == "" {
		t.Skip("VENTVIGIL_TEST_MQTT_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	got := make(capture, 1)
	sub := NewSubscriber(got, slog.New(slog.NewTextHandler(io.Discard, nil)),
		prometheus.NewCounterVec(prometheus.CounterOpts{Name: "r"}, []string{"result"}))
	done := make(chan error, 1)
	go func() { done <- sub.Run(ctx, Config{URL: raw, ClientID: "ventvigil-test"}) }()

	u, _ := url.Parse(raw)
	pub, err := autopaho.NewConnection(ctx, autopaho.ClientConfig{
		ServerUrls: []*url.URL{u}, KeepAlive: 30,
		ClientConfig: paho.ClientConfig{ClientID: "ventvigil-test-pub"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pub.AwaitConnection(ctx); err != nil {
		t.Fatal(err)
	}
	// Publish until the subscriber, which subscribes asynchronously, sees one.
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		_, err := pub.Publish(ctx, &paho.Publish{Topic: "devices/" + string(dev) + "/readings", QoS: 1, Payload: []byte(good)})
		if err != nil {
			t.Fatal(err)
		}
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

func TestRunRejectsBadURL(t *testing.T) {
	sub := NewSubscriber(capture(nil), slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	if err := sub.Run(context.Background(), Config{URL: "://bad"}); err == nil {
		t.Fatal("bad url accepted")
	}
}
