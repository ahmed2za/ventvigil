package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

type fakeSender struct {
	sent []string
	errs map[string]error // by phone
}

func (f *fakeSender) Send(_ context.Context, token string, e domain.Event) error {
	f.sent = append(f.sent, fmt.Sprintf("%s %s", token, e.Type))
	return f.errs[token]
}

func TestPush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		store := newStore()
		store.push = map[string]string{"s1": "gone", "s2": "down", "s3": "ok"}
		sender := &fakeSender{errs: map[string]error{"gone": domain.ErrPushTokenGone, "down": errors.New("503")}}
		var logs bytes.Buffer
		p := NewPush(store, sender, time.Now, slog.New(slog.NewTextHandler(&logs, nil)))
		go p.Run(ctx)

		alert := &domain.Alert{Device: dev, Metric: domain.CO2}
		for _, typ := range []domain.EventType{domain.EventAlertOpened, domain.EventAlertCleared} {
			if err := p.Notify(ctx, domain.Event{Type: typ, Alert: alert}); err != nil {
				t.Fatal(err)
			}
		}
		synctest.Wait()
		want := []string{"down alert.opened", "gone alert.opened", "ok alert.opened", "down alert.cleared", "ok alert.cleared"}
		if !slices.Equal(sender.sent, want) {
			t.Errorf("sent %v", sender.sent)
		}
		if left := slices.Sorted(maps.Values(store.push)); !slices.Equal(left, []string{"down", "ok"}) {
			t.Errorf("phones left: %v", left)
		}
		if strings.Count(logs.String(), "503") != 2 {
			t.Errorf("failures not logged: %s", &logs)
		}

		store.failOn = "ListPush"
		_ = p.Notify(ctx, domain.Event{Type: domain.EventAlertOpened, Alert: alert})
		synctest.Wait()
		if !strings.Contains(logs.String(), "boom") {
			t.Error("store error not logged")
		}
		cancel()
	})
}

func TestPushNeverBlocksIngest(t *testing.T) {
	p := NewPush(newStore(), &fakeSender{}, time.Now, slog.Default())
	for range pushQueue {
		if err := p.Notify(context.Background(), domain.Event{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Notify(context.Background(), domain.Event{}); err == nil {
		t.Fatal("a full queue accepted one more")
	}
}
