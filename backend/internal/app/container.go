package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/ahmed2za/ventvigil/backend/internal/adapter/argon2id"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/espimage"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/fcm"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/httpapi"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/metrics"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/mqtt"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/pki"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/postgres"
	"github.com/ahmed2za/ventvigil/backend/internal/domain"
	"github.com/ahmed2za/ventvigil/backend/internal/service"
)

// Container holds the wired application. Build it once in main.
type Container struct {
	cfg        Config
	log        *slog.Logger
	Pool       *pgxpool.Pool
	Ingest     *service.Ingest
	Catalog    *service.Catalog
	Auth       *service.Auth
	Enrolment  *service.Enrolment
	HTTP       http.Handler
	subscriber *mqtt.Subscriber
	issuer     *pki.Issuer
	push       *service.Push // nil when push is off
}

func Build(ctx context.Context, cfg Config, log *slog.Logger) (*Container, error) {
	issuer, err := pki.Load(cfg.PKIDir)
	if err != nil {
		return nil, fmt.Errorf("VENTVIGIL_PKI_DIR: %w", err)
	}
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	store := postgres.NewStore(pool)
	m := metrics.New()
	hub := httpapi.NewHub(m.LiveClients)
	now := time.Now

	var notifier domain.Notifier = logNotifier{log}
	var push *service.Push
	if cfg.FirebaseKey != "" {
		sender, err := fcm.New(cfg.FirebaseKey, httpapi.EncodeEvent)
		if err != nil {
			pool.Close()
			return nil, fmt.Errorf("VENTVIGIL_FIREBASE_KEY: %w", err)
		}
		push = service.NewPush(store, sender, now, log)
		notifier = push
	}
	var verifier domain.ImageVerifier
	if cfg.ReleaseKey != "" {
		if verifier, err = espimage.New(cfg.ReleaseKey); err != nil {
			pool.Close()
			return nil, fmt.Errorf("VENTVIGIL_RELEASE_KEY: %w", err)
		}
	}
	events := countingPublisher{hub, m}
	ingest := service.NewIngest(store, events, notifier, domain.DefaultThresholds(), cfg.PublishInterval, now, log)
	catalog := service.NewCatalog(store, cfg.PublishInterval, now)
	auth, err := service.NewAuth(store, argon2id.Hasher{P: argon2id.Default}, now)
	if err != nil {
		pool.Close()
		return nil, err
	}
	enrolment := service.NewEnrolment(store, ingest, issuer, now)
	return &Container{
		cfg: cfg, log: log, Pool: pool, Ingest: ingest, Catalog: catalog, Auth: auth, Enrolment: enrolment,
		HTTP: httpapi.New(httpapi.Deps{
			Sessions: auth, Catalog: catalog, Enrolment: enrolment, Updates: service.NewUpdates(store, verifier, now), Hub: hub, Ready: []httpapi.Pinger{store},
			Metrics: m, Log: log, TrustProxy: cfg.TrustProxy,
		}),
		subscriber: mqtt.NewSubscriber(ingest, log, m.Readings),
		issuer:     issuer,
		push:       push,
	}, nil
}

// Start prepares state that needs the database: the bootstrap owner, the
// broker's revocation list and the trackers of alerts left open by the
// previous run.
func (c *Container) Start(ctx context.Context) error {
	if c.cfg.OwnerEmail != "" {
		if err := c.Auth.EnsureOwner(ctx, c.cfg.OwnerEmail, c.cfg.OwnerPassword); err != nil {
			return fmt.Errorf("bootstrap owner: %w", err)
		}
	}
	if err := c.Enrolment.PublishRevoked(ctx); err != nil {
		return fmt.Errorf("revocation list: %w", err)
	}
	return c.Ingest.Restore(ctx)
}

// Run serves HTTP, consumes MQTT and checks for offline devices until ctx ends.
func (c *Container) Run(ctx context.Context) error {
	if err := c.Start(ctx); err != nil {
		return err
	}
	srv := &http.Server{Addr: c.cfg.HTTPAddr, Handler: c.HTTP, ReadHeaderTimeout: 5 * time.Second}
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		c.log.Info("http listening", "addr", c.cfg.HTTPAddr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})
	g.Go(func() error {
		<-ctx.Done()
		stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(stop)
	})
	if c.push != nil {
		g.Go(func() error {
			c.push.Run(ctx)
			return nil
		})
	}
	g.Go(func() error {
		return c.subscriber.Run(ctx, mqtt.Config{URL: c.cfg.MQTTURL, ClientID: c.cfg.MQTTClientID, TLS: c.issuer.TLS()})
	})
	g.Go(func() error {
		tick := time.NewTicker(c.cfg.PublishInterval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
				if err := c.Ingest.CheckOffline(ctx); err != nil && ctx.Err() == nil {
					c.log.Error("offline check failed", "err", err)
				}
			}
		}
	})
	err := g.Wait()
	c.Pool.Close()
	return err
}

type logNotifier struct{ log *slog.Logger }

func (n logNotifier) Notify(_ context.Context, e domain.Event) error {
	a := e.Alert
	n.log.Info("alert changed (push disabled)", "device", a.Device, "metric", a.Metric, "open", a.IsOpen())
	return nil
}

// countingPublisher counts alert events on their way to the hub.
type countingPublisher struct {
	next domain.EventPublisher
	m    *metrics.Metrics
}

func (p countingPublisher) Publish(e domain.Event) {
	switch e.Type {
	case domain.EventAlertOpened:
		p.m.Alerts.WithLabelValues("opened").Inc()
	case domain.EventAlertCleared:
		p.m.Alerts.WithLabelValues("cleared").Inc()
	}
	p.next.Publish(e)
}
