package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const pushQueue = 256

// Push sends alert changes to every signed-in phone. Notify only queues, so a
// slow push service never holds up ingest; Run does the sending.
type Push struct {
	uow    domain.UnitOfWork
	sender domain.PushSender
	now    func() time.Time
	log    *slog.Logger
	queue  chan domain.Event
}

func NewPush(uow domain.UnitOfWork, sender domain.PushSender, now func() time.Time, log *slog.Logger) *Push {
	return &Push{uow: uow, sender: sender, now: now, log: log, queue: make(chan domain.Event, pushQueue)}
}

func (p *Push) Notify(_ context.Context, e domain.Event) error {
	select {
	case p.queue <- e:
		return nil
	default:
		return errors.New("push queue is full")
	}
}

// Run sends queued alerts in order until ctx ends.
func (p *Push) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-p.queue:
			if err := p.deliver(ctx, e); err != nil && ctx.Err() == nil {
				p.log.Warn("push notification failed", "device", e.Alert.Device, "metric", e.Alert.Metric, "err", err)
			}
		}
	}
}

// shortcut: a failed send is not retried, so a push service outage costs that
// notification; add retries with backoff if it shows up in the logs.
func (p *Push) deliver(ctx context.Context, e domain.Event) error {
	var tokens []string
	err := p.uow.Do(ctx, func(tx domain.Tx) (err error) {
		tokens, err = tx.PushTokens().ListActive(ctx, p.now())
		return err
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, token := range tokens {
		err := p.sender.Send(ctx, token, e)
		if errors.Is(err, domain.ErrPushTokenGone) {
			err = p.uow.Do(ctx, func(tx domain.Tx) error { return tx.PushTokens().Delete(ctx, token) })
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
