// SPDX-License-Identifier: Apache-2.0

package notify_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/burnlink/internal/notify/webhook"
	"github.com/ostendorf-cloud/burnlink/internal/store"
	"github.com/ostendorf-cloud/burnlink/internal/store/memstore"
)

type failure struct{ retry bool }

func (failure) Error() string  { return "https://hooks.example.com/x me@example.com" }
func (failure) Reason() string { return "status" }
func (f failure) Retry() bool  { return f.retry }

// world is a fake clock, fake senders and the counts of one notifier.
type world struct {
	mu       sync.Mutex
	now      time.Time
	waits    []time.Duration
	results  []error // what the next sends return
	webhooks []webhook.Message
	mails    []string
	counts   map[string]int
	counted  chan string
	log      bytes.Buffer
	block    chan struct{} // when set, a send waits for it
	entered  chan struct{}
}

func (w *world) next() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.results) == 0 {
		return nil
	}
	err := w.results[0]
	w.results = w.results[1:]
	return err
}

func (w *world) wait(ctx context.Context) error {
	if w.block == nil {
		return nil
	}
	w.entered <- struct{}{}
	select {
	case <-w.block:
		return nil
	case <-ctx.Done():
		return failure{}
	}
}

type hooks struct{ *world }

func (h hooks) Send(ctx context.Context, m webhook.Message) error {
	h.mu.Lock()
	h.webhooks = append(h.webhooks, m)
	h.mu.Unlock()
	if err := h.wait(ctx); err != nil {
		return err
	}
	return h.next()
}

type mails struct{ *world }

func (m mails) Send(_ context.Context, to string, _ time.Time) error {
	m.mu.Lock()
	m.mails = append(m.mails, to)
	m.mu.Unlock()
	return m.next()
}

func (w *world) Notification(channel, result string) {
	w.mu.Lock()
	w.counts[channel+" "+result]++
	w.mu.Unlock()
	if w.counted != nil {
		w.counted <- result
	}
}

func (w *world) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.log.Write(p) //nolint:wrapcheck // A buffer.
}

func (w *world) clock() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

func newWorld(t *testing.T) (*world, *notify.Notifier) {
	t.Helper()
	w := &world{now: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC), counts: map[string]int{}}
	n, err := notify.New(notify.Config{
		Store: store.NewTargets(backend{memstore.New()}), Webhook: hooks{w}, Mail: mails{w}, Metrics: w,
		Logger: slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Now:    w.clock,
		Sleep: func(_ context.Context, d time.Duration) error {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.waits = append(w.waits, d)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return w, n
}

type backend struct{ *memstore.Store }

func (backend) Ping(context.Context) error { return nil }

func keep(t *testing.T, n *notify.Notifier, id string, target notify.Target) {
	t.Helper()
	if err := n.Keep(context.Background(), id, target, time.Hour); err != nil {
		t.Fatal(err)
	}
}

func TestAttempts(t *testing.T) {
	t.Parallel()
	retry, final := failure{retry: true}, failure{}
	tests := []struct {
		name    string
		results []error
		calls   int
		waits   []time.Duration
		count   string
	}{
		{"first try", nil, 1, nil, "webhook sent"},
		{"third try", []error{retry, retry}, 3, []time.Duration{time.Second, 5 * time.Second}, "webhook sent"},
		{"three failures", []error{retry, retry, retry, nil}, 3, []time.Duration{time.Second, 5 * time.Second}, "webhook failed"},
		{"final failure", []error{final}, 1, nil, "webhook failed"},
		{"unknown error", []error{errors.New("x")}, 1, nil, "webhook failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w, n := newWorld(t)
			w.results = tt.results
			label, secret := "Database password", "whsec_x"
			keep(t, n, "id", notify.Target{Webhook: &notify.Webhook{URL: "https://hooks.example.com/x", Label: &label, Secret: &secret}})
			n.Opened("id")
			n.Close(context.Background())

			if len(w.webhooks) != tt.calls || !slices.Equal(w.waits, tt.waits) || w.counts[tt.count] != 1 {
				t.Errorf("calls %d, waits %v, counts %v", len(w.webhooks), w.waits, w.counts)
			}
			for _, m := range w.webhooks {
				if m != w.webhooks[0] || m.Label != label || m.Secret != secret || !strings.HasPrefix(m.ID, "msg_") || !m.Opened.Equal(w.now) {
					t.Errorf("message = %+v", m)
				}
			}
			for _, secretText := range []string{"hooks.example.com", "me@example.com", label, secret} {
				if strings.Contains(w.log.String(), secretText) {
					t.Errorf("the log holds %q: %s", secretText, w.log.String())
				}
			}
			if failed := tt.count == "webhook failed"; failed != strings.Contains(w.log.String(), `"channel":"webhook"`) {
				t.Errorf("log = %s", w.log.String())
			}
		})
	}
}

func TestOneTargetGivesOneNotification(t *testing.T) {
	t.Parallel()
	w, n := newWorld(t)
	keep(t, n, "id", mailTo("me@example.com"))
	n.Opened("id")
	n.Opened("id")
	n.Opened("without a target")
	n.Close(context.Background())
	if len(w.mails) != 1 || w.counts["mail sent"] != 1 {
		t.Errorf("mails %d, counts %v", len(w.mails), w.counts)
	}
	// Nothing runs after Close.
	keep(t, n, "late", mailTo("me@example.com"))
	n.Opened("late")
	n.Close(context.Background())
	if len(w.mails) != 1 {
		t.Error("a delivery started after Close")
	}
}

func TestForgetTakesTheTargetAway(t *testing.T) {
	t.Parallel()
	w, n := newWorld(t)
	keep(t, n, "id", mailTo("me@example.com"))
	n.Forget(context.Background(), "id")
	n.Opened("id")
	n.Close(context.Background())
	if len(w.mails) != 0 {
		t.Error("a forgotten target got a mail")
	}
}

func open(t *testing.T, w *world, n *notify.Notifier, id, address string) string {
	t.Helper()
	keep(t, n, id, mailTo(address))
	n.Opened(id)
	select {
	case result := <-w.counted:
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was counted")
		return ""
	}
}

func TestMailLimits(t *testing.T) {
	t.Parallel()
	w, n := newWorld(t)
	w.counted = make(chan string, 1)

	for i := range 3 {
		if got := open(t, w, n, fmt.Sprint("a", i), "me@example.com"); got != "sent" {
			t.Fatalf("mail %d = %s", i, got)
		}
	}
	// Another case is the same address.
	if got := open(t, w, n, "a3", "Me@Example.com"); got != "dropped" {
		t.Errorf("fourth mail = %s", got)
	}
	// 3 of 100 are used, and the dropped one took none.
	for i := range 97 {
		if got := open(t, w, n, fmt.Sprint("b", i), fmt.Sprintf("r%d@example.com", i)); got != "sent" {
			t.Fatalf("mail %d of all = %s", i+4, got)
		}
	}
	if got := open(t, w, n, "c", "new@example.com"); got != "dropped" {
		t.Errorf("mail 101 = %s", got)
	}
	w.mu.Lock()
	w.now = w.now.Add(time.Hour)
	w.mu.Unlock()
	if got := open(t, w, n, "d", "me@example.com"); got != "sent" {
		t.Errorf("after an hour = %s", got)
	}
}

func TestOneDeliveryTooManyIsDroppedAndCloseCutsOff(t *testing.T) {
	t.Parallel()
	w, n := newWorld(t)
	w.block, w.entered = make(chan struct{}), make(chan struct{}, 256)

	for i := range 256 {
		keep(t, n, fmt.Sprint(i), hook("https://hooks.example.com/x"))
		n.Opened(fmt.Sprint(i))
	}
	for range 256 {
		<-w.entered
	}
	w.counted = make(chan string, 512)
	keep(t, n, "one more", hook("https://hooks.example.com/x"))
	n.Opened("one more")
	if got := <-w.counted; got != "dropped" {
		t.Fatalf("delivery 257 = %s", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	n.Close(ctx) // The senders still block: Close gives up and cuts them off.
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.counts["webhook failed"] != 256 {
		t.Errorf("counts = %v", w.counts)
	}
}

func TestMailDroppedForWantOfASlotUsesNoLimit(t *testing.T) {
	t.Parallel()
	w, n := newWorld(t)
	w.block, w.entered = make(chan struct{}), make(chan struct{}, 256)
	for i := range 256 {
		keep(t, n, fmt.Sprint(i), hook("https://hooks.example.com/x"))
		n.Opened(fmt.Sprint(i))
	}
	for range 256 {
		<-w.entered
	}
	w.counted = make(chan string, 512)
	for i := range 3 {
		if got := open(t, w, n, fmt.Sprint("busy", i), "me@example.com"); got != "dropped" {
			t.Fatalf("mail without a slot = %s", got)
		}
	}
	close(w.block)
	for range 256 {
		<-w.counted
	}
	// A slot is free only after its delivery returned, which Close waits for. So the next
	// notification may still find none: send webhooks until one gets through.
	for i := 0; ; i++ {
		keep(t, n, fmt.Sprint("probe", i), hook("https://hooks.example.com/x"))
		n.Opened(fmt.Sprint("probe", i))
		if <-w.counted == "sent" {
			break
		}
	}
	if got := open(t, w, n, "free", "me@example.com"); got != "sent" {
		t.Errorf("mail after the drops = %s", got)
	}
	n.Close(context.Background())
}
