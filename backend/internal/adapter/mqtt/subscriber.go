package mqtt

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

type Ingester interface {
	Handle(ctx context.Context, r domain.Reading) error
}

// Subscriber turns broker messages into Ingest calls.
type Subscriber struct {
	ingest  Ingester
	log     *slog.Logger
	results *prometheus.CounterVec
}

func NewSubscriber(ingest Ingester, log *slog.Logger, results *prometheus.CounterVec) *Subscriber {
	return &Subscriber{ingest: ingest, log: log, results: results}
}

// OnMessage handles one publish and returns the outcome label it counted.
func (s *Subscriber) OnMessage(ctx context.Context, topic string, body []byte) string {
	result := s.handle(ctx, topic, body)
	s.results.WithLabelValues(result).Inc()
	return result
}

func (s *Subscriber) handle(ctx context.Context, topic string, body []byte) string {
	id, err := DeviceFromTopic(topic)
	if err != nil {
		s.log.Warn("reading rejected", "topic", topic, "err", err)
		return "invalid"
	}
	r, err := Decode(id, body)
	if err == nil {
		err = s.ingest.Handle(ctx, r)
	}
	switch {
	case err == nil:
		return "stored"
	case errors.Is(err, errPayload), errors.Is(err, domain.ErrInvalidReading):
		s.log.Warn("reading rejected", "device", id, "err", err)
		return "invalid"
	case errors.Is(err, domain.ErrUnknownDevice), errors.Is(err, domain.ErrDeviceRevoked):
		s.log.Warn("reading from inactive device", "device", id, "err", err)
		return "rejected"
	default:
		// shortcut: the message is still acknowledged, so a database outage
		// loses it; switch to manual acks if readings must survive outages.
		s.log.Error("reading not stored", "device", id, "err", err)
		return "error"
	}
}

type Config struct {
	URL      string // mqtts://host:8883 in production
	ClientID string
	TLS      *tls.Config // client certificate and CA; nil for a plain dev broker
}

// Run connects, subscribes on every (re)connection and blocks until ctx ends.
func (s *Subscriber) Run(ctx context.Context, cfg Config) error {
	u, err := url.Parse(cfg.URL)
	if err != nil {
		return fmt.Errorf("mqtt url: %w", err)
	}
	cm, err := autopaho.NewConnection(ctx, autopaho.ClientConfig{
		ServerUrls: []*url.URL{u},
		TlsCfg:     cfg.TLS,
		KeepAlive:  30,
		// A persistent session lets the broker queue QoS 1 readings while we restart.
		CleanStartOnInitialConnection: false,
		SessionExpiryInterval:         3600,
		ReconnectBackoff:              autopaho.NewConstantBackoff(2 * time.Second),
		OnConnectionUp: func(cm *autopaho.ConnectionManager, _ *paho.Connack) {
			s.log.Info("mqtt connected", "url", u.Redacted())
			go func() {
				subCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				_, err := cm.Subscribe(subCtx, &paho.Subscribe{Subscriptions: []paho.SubscribeOptions{{Topic: ReadingsTopic, QoS: 1}}})
				if err != nil {
					s.log.Error("mqtt subscribe failed", "err", err)
				}
			}()
		},
		OnConnectError: func(err error) { s.log.Warn("mqtt connect failed", "err", err) },
		ClientConfig: paho.ClientConfig{
			ClientID: cfg.ClientID,
			OnPublishReceived: []func(paho.PublishReceived) (bool, error){
				func(pr paho.PublishReceived) (bool, error) {
					s.OnMessage(ctx, pr.Packet.Topic, pr.Packet.Payload)
					return true, nil
				},
			},
		},
	})
	if err != nil {
		return err
	}
	<-ctx.Done()
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = cm.Disconnect(stop)
	return nil
}
