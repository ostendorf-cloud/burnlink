// SPDX-License-Identifier: Apache-2.0

package httpserver_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/metrics"
	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/burnlink/internal/notify/mail"
	"github.com/ostendorf-cloud/burnlink/internal/notify/webhook"
	"github.com/ostendorf-cloud/burnlink/internal/store"
)

// receiver takes the place of the webhook and the mail client.
type receiver struct {
	mu       sync.Mutex
	webhooks []webhook.Message
	mails    []string
	hang     chan struct{} // when set, a webhook waits for it
}

func (r *receiver) Send(_ context.Context, m webhook.Message) error {
	if r.hang != nil {
		<-r.hang
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.webhooks = append(r.webhooks, m)
	return nil
}

type mailbox struct{ *receiver }

func (m mailbox) Send(_ context.Context, to string, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mails = append(m.mails, to)
	return nil
}

func (r *receiver) count() (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.webhooks), len(r.mails)
}

func notifyEnv(t *testing.T, config func(*notify.Config)) *env {
	t.Helper()
	return newEnv(t, options{logLevel: slog.LevelDebug, notify: func(s *countingStore, m *metrics.Metrics, logger *slog.Logger) *notify.Notifier {
		cfg := notify.Config{
			Store: store.NewTargets(s), Metrics: m, Logger: logger,
			Sleep: func(context.Context, time.Duration) error { return nil },
		}
		config(&cfg)
		n, err := notify.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}})
}

func both(r *receiver) func(*notify.Config) {
	return func(c *notify.Config) { c.Webhook, c.Mail = r, mailbox{r} }
}

const (
	hookNotify = `{"webhook":{"url":"https://hooks.example.com/x","label":"Database password"}}`
	mailNotify = `{"mail":{"address":"me@example.com"}}`
)

func createBody(notifyJSON string) string {
	if notifyJSON == "" {
		return fmt.Sprintf(`{"ciphertext":%q}`, ciphertextOf(10))
	}
	return fmt.Sprintf(`{"ciphertext":%q,"notify":%s}`, ciphertextOf(10), notifyJSON)
}

func (e *env) createNotified(t *testing.T, notifyJSON string) (string, response) {
	t.Helper()
	res := e.do("POST", "/api/v1/secrets", createBody(notifyJSON), jsonHeaders)
	var out gen.CreateSecretResponse
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil || res.Status != http.StatusCreated {
		t.Fatalf("create = %d %s", res.Status, res.Body)
	}
	return out.Id, res
}

func (e *env) open(id string) response {
	return e.do("POST", "/api/v1/secrets/"+id+"/open", "{}", jsonHeaders)
}

// settle waits for every delivery. Nothing is delivered after it.
func (e *env) settle() { e.notifier.Close(context.Background()) }

func TestAnOpenedSecretNotifiesOnce(t *testing.T) {
	t.Parallel()
	r := &receiver{}
	e := notifyEnv(t, both(r))
	hooked, _ := e.createNotified(t, hookNotify)
	mailed, _ := e.createNotified(t, mailNotify)

	e.do("HEAD", "/api/v1/secrets/"+hooked, "", nil)
	e.do("HEAD", "/api/v1/secrets/"+mailed, "", nil)
	e.open("x")
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { e.open(hooked) })
		wg.Go(func() { e.open(mailed) })
	}
	wg.Wait()
	e.open(hooked)
	e.settle()

	if hooks, mails := r.count(); hooks != 1 || mails != 1 {
		t.Fatalf("webhooks %d, mails %d", hooks, mails)
	}
	if m := r.webhooks[0]; m.URL != "https://hooks.example.com/x" || m.Label != "Database password" || m.Secret != "" || strings.Contains(m.ID, hooked) {
		t.Errorf("message = %+v", m)
	}
	if r.mails[0] != "me@example.com" {
		t.Errorf("mail to %s", r.mails[0])
	}
}

func TestNoNotificationWithoutAnOpen(t *testing.T) {
	t.Parallel()
	r := &receiver{}
	e := notifyEnv(t, both(r))
	body := fmt.Sprintf(`{"ciphertext":%q,"lifetimeSeconds":60,"notify":%s}`, ciphertextOf(10), hookNotify)
	res := e.do("POST", "/api/v1/secrets", body, jsonHeaders)
	var out gen.CreateSecretResponse
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatal(err)
	}
	e.do("HEAD", "/api/v1/secrets/"+out.Id, "", nil)
	e.clock.Advance(2 * time.Minute)
	if res := e.open(out.Id); res.Status != http.StatusNotFound {
		t.Errorf("open of an expired secret = %d", res.Status)
	}
	e.settle()
	if hooks, mails := r.count(); hooks+mails != 0 {
		t.Errorf("webhooks %d, mails %d", hooks, mails)
	}
}

func TestAHangingReceiverDoesNotDelayTheOpen(t *testing.T) {
	t.Parallel()
	r := &receiver{hang: make(chan struct{})}
	e := notifyEnv(t, both(r))
	id, _ := e.createNotified(t, hookNotify)
	done := make(chan response, 1)
	go func() { done <- e.open(id) }()
	select {
	case res := <-done:
		if res.Status != http.StatusOK {
			t.Errorf("open = %d", res.Status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the open waits for the receiver")
	}
	close(r.hang)
	e.settle()
}

func TestTheAnswersAreTheSameWithAndWithoutANotification(t *testing.T) {
	t.Parallel()
	e := notifyEnv(t, both(&receiver{}))

	answers := func(notifyJSON string) []string {
		id, created := e.createNotified(t, notifyJSON)
		var out map[string]string
		if err := json.Unmarshal([]byte(created.Body), &out); err != nil {
			t.Fatal(err)
		}
		return []string{
			refusal(response{Status: created.Status, Header: created.Header, Body: strings.Replace(created.Body, id, "ID", 1)}),
			refusal(e.open(id)),
			refusal(e.open(id)),
		}
	}
	plain := answers("")
	for _, notifyJSON := range []string{hookNotify, mailNotify} {
		for i, got := range answers(notifyJSON) {
			if got != plain[i] {
				t.Errorf("answer %d differs:\n%s\n---\n%s", i, got, plain[i])
			}
		}
	}
	e.settle()
}

func TestCreateRefusesANotification(t *testing.T) {
	t.Parallel()
	onlyMail := func(c *notify.Config) { c.Mail = mailbox{&receiver{}} }
	for _, tt := range []struct {
		name   string
		config func(*notify.Config)
		notify string
		detail string
	}{
		{"both off", nil, mailNotify, "notify.mail is not switched on"},
		{"channel off", onlyMail, hookNotify, "notify.webhook is not switched on"},
		{"both channels", both(&receiver{}), `{"mail":{"address":"a@example.com"},"webhook":{"url":"https://a.example"}}`, "exactly one"},
		{"empty", both(&receiver{}), `{}`, "exactly one"},
		{"null", both(&receiver{}), `null`, "the contract"},
		{"not an object", both(&receiver{}), `"mail"`, "the contract"},
		{"null channel", both(&receiver{}), `{"mail":null}`, "the contract"},
		{"null field", both(&receiver{}), `{"webhook":{"url":"https://a.example","label":null}}`, "the contract"},
		{"unknown field", both(&receiver{}), `{"sms":{}}`, "the contract"},
		{"unknown nested field", both(&receiver{}), `{"mail":{"address":"a@example.com","name":"x"}}`, "the contract"},
		{"other case", both(&receiver{}), `{"webhook":{"URL":"https://a.example"}}`, "the contract"},
		{"other case of a channel", both(&receiver{}), `{"Mail":{"address":"a@example.com"}}`, "the contract"},
		{"a refused url", both(&receiver{}), `{"webhook":{"url":"http://secret-host.example"}}`, "notify.webhook.url must use https"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var e *env
			if tt.config == nil {
				e = newEnv(t, options{})
			} else {
				e = notifyEnv(t, tt.config)
			}
			res := e.do("POST", "/api/v1/secrets", createBody(tt.notify), jsonHeaders)
			if res.Status != http.StatusBadRequest || !strings.Contains(res.Body, tt.detail) || !strings.Contains(res.Body, "validation_failed") {
				t.Errorf("answer = %d %s", res.Status, res.Body)
			}
			if strings.Contains(res.Body, "secret-host") {
				t.Error("the answer holds the value")
			}
			if e.store.calls.Load() != 0 {
				t.Error("the store was called")
			}
		})
	}
}

func TestConfigReportsTheChannels(t *testing.T) {
	t.Parallel()
	e := notifyEnv(t, func(c *notify.Config) { c.Mail = mailbox{&receiver{}} })
	res := e.do("GET", "/api/v1/config", "", nil)
	if !strings.Contains(res.Body, `"notify":{"mail":true,"webhook":false}`) {
		t.Errorf("config = %s", res.Body)
	}
}

func TestTheLargestCiphertextFitsNextToTheLargestNotify(t *testing.T) {
	t.Parallel()
	e := notifyEnv(t, both(&receiver{}))
	prefix := "https://hooks.example.com/"
	// Every quote is escaped to two bytes.
	body, err := json.Marshal(map[string]any{
		"ciphertext":      ciphertextOf(maxBytes),
		"lifetimeSeconds": 604800,
		"notify": map[string]any{"webhook": map[string]string{
			"url":    prefix + strings.Repeat(`"`, 2048-len(prefix)),
			"secret": "whsec_" + base64.StdEncoding.EncodeToString(make([]byte, 64)),
			"label":  strings.Repeat("😀", 64),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res := e.do("POST", "/api/v1/secrets", string(body), jsonHeaders); res.Status != http.StatusCreated {
		t.Errorf("create = %d %s", res.Status, res.Body)
	}
}

func TestAStoreThatFailsStoresNothing(t *testing.T) {
	t.Parallel()
	e := notifyEnv(t, both(&receiver{}))
	e.store.failing.Store(true)
	if res := e.do("POST", "/api/v1/secrets", createBody(mailNotify), jsonHeaders); res.Status != http.StatusInternalServerError {
		t.Errorf("create = %d", res.Status)
	}
	// Only the target was tried.
	if got := e.store.calls.Load(); got != 1 {
		t.Errorf("store calls = %d, want 1", got)
	}
}

// Neither the log nor the metrics hold what a notification is made of, also when delivery fails
// with the errors of the real clients.
func TestAFailedNotificationLeaksNothing(t *testing.T) {
	t.Parallel()
	// A port nothing listens on.
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	mailer, err := mail.NewClient(mail.Config{Addr: addr, From: "burnlink@example.com", Security: mail.Plain})
	if err != nil {
		t.Fatal(err)
	}
	e := notifyEnv(t, func(c *notify.Config) { c.Webhook, c.Mail = webhook.NewClient(false), mailer })

	const (
		hookURL = "https://localhost/private-path"
		label   = "label-nobody-sees"
		secret  = "whsec_c2VjcmV0LXNpZ25pbmcta2V5LW5vYm9keS1zZWVz" //nolint:gosec // A test value.
		address = "recipient-nobody-sees@example.com"
	)
	hooked, _ := e.createNotified(t, fmt.Sprintf(`{"webhook":{"url":%q,"label":%q,"secret":%q}}`, hookURL, label, secret))
	mailed, _ := e.createNotified(t, fmt.Sprintf(`{"mail":{"address":%q}}`, address))
	e.open(hooked)
	e.open(mailed)
	e.settle()

	rec := httptest.NewRecorder()
	e.metrics.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), "GET", "/metrics", nil))
	for _, want := range []string{
		`burnlink_notifications_total{channel="webhook",result="failed"} 1`,
		`burnlink_notifications_total{channel="mail",result="failed"} 1`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("the metrics lack %s", want)
		}
	}
	logs := e.log.String()
	for _, want := range []string{`"reason":"address_refused"`, `"reason":"connection"`} {
		if !strings.Contains(logs, want) {
			t.Errorf("the log lacks %s:\n%s", want, logs)
		}
	}
	for _, never := range []string{hooked, mailed, hookURL, "localhost", "private-path", label, secret, "recipient-nobody-sees"} {
		if strings.Contains(logs, never) {
			t.Errorf("the log holds %q:\n%s", never, logs)
		}
		if strings.Contains(rec.Body.String(), never) {
			t.Errorf("the metrics hold %q", never)
		}
	}
}
