// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/metrics"
	"github.com/ostendorf-cloud/burnlink/internal/notify/webhook"
	"github.com/ostendorf-cloud/burnlink/internal/ratelimit"
)

const (
	// maxDeliveries is how many deliveries run at once. One more is dropped.
	maxDeliveries = 256
	// storeTimeout bounds one call to the store outside a request.
	storeTimeout = 5 * time.Second
	// mailPerAddress and mailTotal are how many mails can go out at once, to one address and in
	// all. Both buckets are full again after mailPer.
	mailPerAddress = 3
	mailTotal      = 100
	mailPer        = time.Hour
	// reasonStore is the reason when the target could not be read.
	reasonStore = "store"
)

// backoff is the time before the second and the third attempt.
var backoff = [...]time.Duration{time.Second, 5 * time.Second}

// Store keeps the targets. *store.Targets is the production implementation.
type Store interface {
	Put(ctx context.Context, id string, target []byte, ttl time.Duration) error
	Take(ctx context.Context, id string) ([]byte, bool, error)
}

// WebhookSender makes one attempt. *webhook.Client is the production implementation.
type WebhookSender interface {
	Send(ctx context.Context, m webhook.Message) error
}

// MailSender makes one attempt. *mail.Client is the production implementation.
type MailSender interface {
	Send(ctx context.Context, to string, opened time.Time) error
}

// Recorder counts the notifications.
type Recorder interface {
	Notification(channel, result string)
}

var _ Recorder = (*metrics.Metrics)(nil)

// attemptError is what the senders return: a reason that is safe for a log.
type attemptError interface {
	error
	Reason() string
	Retry() bool
}

// Config is everything New needs. Store is required, and at least one sender. A channel is on when
// its sender is set.
type Config struct {
	Store        Store
	Webhook      WebhookSender
	Mail         MailSender
	AllowPrivate bool
	// Logger defaults to slog.Default.
	Logger *slog.Logger
	// Metrics is optional.
	Metrics Recorder
	// Now defaults to time.Now.
	Now func() time.Time
	// Sleep waits for d or for the end of ctx. It defaults to a timer.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Notifier stores the targets and delivers the notifications. Build it with New.
type Notifier struct {
	cfg        Config
	rules      Rules
	perAddress *ratelimit.Limiter
	total      *ratelimit.Limiter
	slots      chan struct{}

	// ctx ends when Close gives up waiting.
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	closed  bool
	running sync.WaitGroup
}

// New validates cfg and returns a Notifier.
func New(cfg Config) (*Notifier, error) {
	if cfg.Store == nil || (cfg.Webhook == nil && cfg.Mail == nil) {
		return nil, errors.New("notify: a store and a sender are required")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Sleep == nil {
		cfg.Sleep = sleep
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Notifier{
		cfg:        cfg,
		rules:      Rules{Webhook: cfg.Webhook != nil, Mail: cfg.Mail != nil, AllowPrivate: cfg.AllowPrivate},
		perAddress: ratelimit.New(mailPerAddress, mailPer, ratelimit.MaxAddresses, cfg.Now),
		total:      ratelimit.New(mailTotal, mailPer, 1, cfg.Now),
		slots:      make(chan struct{}, maxDeliveries),
		ctx:        ctx,
		cancel:     cancel,
	}, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("notify: wait: %w", ctx.Err())
	case <-t.C:
		return nil
	}
}

// Channels reports which channels are on.
func (n *Notifier) Channels() (webhookOn, mailOn bool) { return n.rules.Webhook, n.rules.Mail }

// Validate checks a target, see Rules.Validate.
func (n *Notifier) Validate(t Target) error { return n.rules.Validate(t) }

// Keep stores the target of the secret id for ttl.
func (n *Notifier) Keep(ctx context.Context, id string, t Target, ttl time.Duration) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return errors.New("notify: encode the target")
	}
	if err := n.cfg.Store.Put(ctx, id, raw, ttl); err != nil {
		return fmt.Errorf("notify: keep the target: %w", err)
	}
	return nil
}

// Forget takes the target of a secret that was not stored. It is best effort: a target left behind
// expires, and nothing reads it.
func (n *Notifier) Forget(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	_, _, _ = n.cfg.Store.Take(ctx, id)
}

// Opened delivers the notification of the secret id, if it has a target. Call it only for the one
// reader who got the secret. It returns at once.
func (n *Notifier) Opened(id string) {
	opened := n.cfg.Now()
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return
	}
	n.running.Go(func() { n.deliver(id, opened) })
}

// Close waits for the running deliveries until ctx ends, then cuts off the rest.
func (n *Notifier) Close(ctx context.Context) {
	n.mu.Lock()
	n.closed = true
	n.mu.Unlock()

	done := make(chan struct{})
	go func() {
		n.running.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		n.cancel()
		<-done
	}
	n.cancel()
}

func (n *Notifier) deliver(id string, opened time.Time) {
	raw, found, err := n.take(id)
	if err != nil {
		n.logFailure("", reasonStore)
		return
	}
	if !found {
		return
	}
	var t Target
	if err := json.Unmarshal(raw, &t); err != nil {
		n.logFailure("", reasonStore)
		return
	}
	switch {
	case t.Webhook != nil:
		n.webhook(*t.Webhook, opened)
	case t.Mail != nil:
		n.mail(t.Mail.Address, opened)
	}
}

func (n *Notifier) take(id string) ([]byte, bool, error) {
	ctx, cancel := context.WithTimeout(n.ctx, storeTimeout)
	defer cancel()
	raw, found, err := n.cfg.Store.Take(ctx, id)
	if err != nil {
		return nil, false, fmt.Errorf("notify: take the target: %w", err)
	}
	return raw, found, nil
}

func (n *Notifier) webhook(w Webhook, opened time.Time) {
	// The operator may have switched the channel off since the secret was stored.
	if n.cfg.Webhook == nil {
		n.count(ChannelWebhook, metrics.NotificationDropped)
		return
	}
	release, ok := n.slot(ChannelWebhook)
	if !ok {
		return
	}
	defer release()
	var random [16]byte
	// Read never fails: the process ends when the system has no randomness.
	_, _ = rand.Read(random[:])
	m := webhook.Message{URL: w.URL, ID: "msg_" + hex.EncodeToString(random[:]), Opened: opened}
	if w.Secret != nil {
		m.Secret = *w.Secret
	}
	if w.Label != nil {
		m.Label = *w.Label
	}
	n.attempts(ChannelWebhook, func(ctx context.Context) error { return n.cfg.Webhook.Send(ctx, m) })
}

func (n *Notifier) mail(address string, opened time.Time) {
	if n.cfg.Mail == nil {
		n.count(ChannelMail, metrics.NotificationDropped)
		return
	}
	// The slot first, so a mail that cannot run now uses up no limit.
	release, ok := n.slot(ChannelMail)
	if !ok {
		return
	}
	defer release()
	// The address first, so a full one does not use up the budget of all.
	if !n.perAddress.Allow(strings.ToLower(address)) || !n.total.Allow("") {
		n.count(ChannelMail, metrics.NotificationDropped)
		return
	}
	n.attempts(ChannelMail, func(ctx context.Context) error { return n.cfg.Mail.Send(ctx, address, opened) })
}

// slot reserves one of the maxDeliveries places and counts a drop when none is free.
func (n *Notifier) slot(channel string) (release func(), ok bool) {
	select {
	case n.slots <- struct{}{}:
		return func() { <-n.slots }, true
	default:
		n.count(channel, metrics.NotificationDropped)
		return nil, false
	}
}

// attempts calls send until it succeeds, at most once more for every entry of backoff. The caller
// holds a slot.
func (n *Notifier) attempts(channel string, send func(context.Context) error) {
	for attempt := 0; ; attempt++ {
		err := send(n.ctx)
		if err == nil {
			n.count(channel, metrics.NotificationSent)
			return
		}
		reason, retry := "connection", false
		var failure attemptError
		if errors.As(err, &failure) {
			reason, retry = failure.Reason(), failure.Retry()
		}
		if !retry || attempt >= len(backoff) || n.cfg.Sleep(n.ctx, backoff[attempt]) != nil {
			n.count(channel, metrics.NotificationFailed)
			n.logFailure(channel, reason)
			return
		}
	}
}

func (n *Notifier) count(channel, result string) {
	if n.cfg.Metrics != nil {
		n.cfg.Metrics.Notification(channel, result)
	}
}

// logFailure logs the channel and a reason from a fixed list, never the text of an error: it can
// hold the URL, the address or an echo of the mail.
func (n *Notifier) logFailure(channel, reason string) {
	attrs := []slog.Attr{slog.String("reason", reason)}
	if channel != "" {
		attrs = append(attrs, slog.String("channel", channel))
	}
	n.cfg.Logger.LogAttrs(n.ctx, slog.LevelWarn, "notification failed", attrs...)
}
