package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Tural-HS/Nebula/internal/store"
	"github.com/Tural-HS/Nebula/internal/webpush"
	"github.com/Tural-HS/Nebula/internal/worker"
)

// pushTTL is how long a push service keeps a message for an offline phone.
const pushTTL = 12 * time.Hour

// pushSender builds the VAPID sender once: the key never changes, and its
// signed tokens are meant to be reused.
func (e *Engine) pushSender(ctx context.Context) (*webpush.Sender, error) {
	e.pushMu.Lock()
	defer e.pushMu.Unlock()
	if e.push != nil {
		return e.push, nil
	}
	_, private, err := e.Store.PushKey(ctx)
	if err != nil {
		return nil, err
	}
	s, err := webpush.NewSender(e.HTTP, private, e.PublicURL)
	if err != nil {
		return nil, err
	}
	e.push = s
	return s, nil
}

// sendPush sends one device its new notifications (ADR-0151).
func (e *Engine) sendPush(ctx context.Context, j store.Job) error {
	p, err := decode[struct {
		SubscriptionID uuid.UUID `json:"subscription_id"`
	}](j)
	if err != nil {
		return err
	}
	if e.PublicURL == "" {
		return nil // push is off (the API refuses subscriptions too)
	}
	b, err := e.Store.PendingPush(ctx, p.SubscriptionID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && len(b.Messages) == 0) {
		return nil
	}
	if err != nil {
		return err
	}
	if !e.HTTPOpts.AllowPrivate && !webpush.KnownHost(b.Target.Endpoint) {
		return e.Store.DropPushSubscription(ctx, p.SubscriptionID)
	}
	sender, err := e.pushSender(ctx)
	if err != nil {
		return err
	}
	for _, m := range b.Messages {
		body, err := json.Marshal(m)
		if err != nil {
			return worker.Permanent(err)
		}
		err = sender.Send(ctx, b.Target, body, pushTTL)
		var refused *webpush.StatusError
		switch {
		case errors.Is(err, webpush.ErrGone):
			return e.Store.DropPushSubscription(ctx, p.SubscriptionID)
		case errors.As(err, &refused) && !refused.Temporary():
			return worker.Permanent(fmt.Errorf("push: %w", err))
		case err != nil:
			return err
		}
		mark := m.ID
		if m.Count > 0 {
			mark = b.LastID
		}
		if err := e.Store.MarkPushed(ctx, p.SubscriptionID, mark); err != nil {
			return err
		}
	}
	return nil
}
