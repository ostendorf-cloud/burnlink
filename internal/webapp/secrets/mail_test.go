// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package secrets

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/burnlink/internal/store/memstore"
)

const reader = "anna.schmidt@private-mail.example"

func mailBody(addr string) string {
	return `{"ciphertext":"` + b64 + `","notifyMail":` + jsonString(addr) + `}`
}

func TestStoreRefusesAnInvalidNotifyMail(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		addr string
	}{
		{name: "no at sign", addr: "anna.private-mail.example"},
		{name: "display name", addr: "Anna <anna@private-mail.example>"},
		{name: "header injection", addr: "anna@private-mail.example\r\nBcc: victim@other.example"},
		{name: "line feed", addr: "anna@private-mail.example\nBcc: victim@other.example"},
		{name: "two recipients", addr: "anna@private-mail.example,victim@other.example"},
		{name: "quoted local part", addr: `"anna smith"@private-mail.example`},
		{name: "address literal", addr: "anna@[192.0.2.1]"},
		{name: "single label domain", addr: "anna@localhost"},
		{name: "unicode", addr: "änna@private-mail.example"},
		{name: "too long", addr: strings.Repeat("a", notify.MaxMailBytes) + "@private-mail.example"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			hn := newHarness(t, withNotifier(&fakeNotifier{}))
			rec := hn.do(http.MethodPost, "/api/v1/secrets", mailBody(tc.addr))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400, body %s", rec.Code, rec.Body)
			}
			if got := errorCode(t, rec); got != "invalid_argument" {
				t.Errorf("error code = %q, want invalid_argument", got)
			}
			for _, part := range []string{"anna", "private-mail", "victim", "Bcc", "192.0.2.1"} {
				if strings.Contains(rec.Body.String(), part) {
					t.Errorf("body %s repeats %q", rec.Body, part)
				}
			}
			if hn.puts.Load() != 0 {
				t.Errorf("a refused request stored %d keys, want 0", hn.puts.Load())
			}
		})
	}
}

// A server without a relay answers a mail target exactly as it answers an
// invalid one, so the answer does not tell a stranger whether mail is on.
func TestStoreRefusesNotifyMailWithoutARelay(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		opt  func(*Config)
	}{
		{name: "no notifier at all", opt: func(*Config) {}},
		{name: "notifier without a relay", opt: withNotifier(&fakeNotifier{noMail: true})},
	}
	invalid := newHarness(t, withNotifier(&fakeNotifier{})).do(http.MethodPost, "/api/v1/secrets", mailBody("nonsense"))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			hn := newHarness(t, tc.opt)
			rec := hn.do(http.MethodPost, "/api/v1/secrets", mailBody(reader))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400, body %s", rec.Code, rec.Body)
			}
			if rec.Body.String() != invalid.Body.String() {
				t.Errorf("body = %s, want the answer to an invalid address, %s", rec.Body, invalid.Body)
			}
			if hn.puts.Load() != 0 {
				t.Errorf("a refused request stored %d keys, want 0", hn.puts.Load())
			}
		})
	}
}

func TestStoreRefusesBothTargets(t *testing.T) {
	t.Parallel()

	hn := newHarness(t, withNotifier(&fakeNotifier{}))
	body := `{"ciphertext":"` + b64 + `","notifyUrl":` + jsonString(hook) + `,"notifyMail":` + jsonString(reader) + `}`
	rec := hn.do(http.MethodPost, "/api/v1/secrets", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body %s", rec.Code, rec.Body)
	}
	for _, part := range []string{"hooks.example.com", "t0ken", "anna", "private-mail"} {
		if strings.Contains(rec.Body.String(), part) {
			t.Errorf("body %s repeats %q", rec.Body, part)
		}
	}
	if hn.puts.Load() != 0 {
		t.Errorf("a refused request stored %d keys, want 0", hn.puts.Load())
	}
}

func TestStoreAcceptsTheLongestAddress(t *testing.T) {
	t.Parallel()

	// 64 characters before the at sign, labels of 63 at most, 254 in total.
	addr := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 57) + ".org"
	if len(addr) != notify.MaxMailBytes {
		t.Fatalf("fixture is %d bytes, want %d", len(addr), notify.MaxMailBytes)
	}
	hn := newHarness(t, withNotifier(&fakeNotifier{}))
	rec := hn.do(http.MethodPost, "/api/v1/secrets", mailBody(addr))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201, body %s", rec.Code, rec.Body)
	}
}

func TestOpenSendsTheMailOnceAndDeletesTheAddress(t *testing.T) {
	t.Parallel()

	n := &fakeNotifier{}
	hn := newHarness(t, withNotifier(n))
	id := hn.put(mailBody(reader))

	hn.do(http.MethodHead, "/api/v1/secrets/"+id, "")
	if got := len(n.deliveries()); got != 0 {
		t.Fatalf("%d notifications before the secret was opened, want 0", got)
	}

	rec := hn.do(http.MethodPost, "/api/v1/secrets/"+id+"/open", "{}")
	if rec.Code != http.StatusOK {
		t.Fatalf("open = %d, body %s", rec.Code, rec.Body)
	}
	got := n.deliveries()
	if len(got) != 1 {
		t.Fatalf("%d notifications, want 1", len(got))
	}
	if got[0].id != id || got[0].target != notify.MailTarget(reader) || !got[0].redeemedAt.Equal(*hn.now) {
		t.Errorf("delivery = %+v, want the id, the mail target and the time of the open", got[0])
	}

	target, err := hn.vault.TakeTarget(t.Context(), id)
	if err != nil || target != "" {
		t.Errorf("TakeTarget() after open = %q, %v, want the address gone", target, err)
	}
	if rec := hn.do(http.MethodPost, "/api/v1/secrets/"+id+"/open", "{}"); rec.Code != http.StatusNotFound {
		t.Errorf("second open = %d, want 404", rec.Code)
	}
	if got := len(n.deliveries()); got != 1 {
		t.Errorf("%d notifications after a second open, want still 1", got)
	}
}

func TestMailAddressExpiresWithTheSecret(t *testing.T) {
	t.Parallel()

	hn := newHarness(t, withNotifier(&fakeNotifier{}))
	id := hn.put(`{"ciphertext":"` + b64 + `","lifetimeSeconds":60,"notifyMail":` + jsonString(reader) + `}`)
	*hn.now = hn.now.Add(61 * time.Second)

	target, err := hn.vault.TakeTarget(t.Context(), id)
	if err != nil || target != "" {
		t.Errorf("TakeTarget() after the lifetime = %q, %v, want the address gone", target, err)
	}
}

func TestMailAddressIsNeverAnswered(t *testing.T) {
	t.Parallel()

	hn := newHarness(t, withNotifier(&fakeNotifier{}))
	rec := hn.do(http.MethodPost, "/api/v1/secrets", mailBody(reader))
	if rec.Code != http.StatusCreated {
		t.Fatalf("store = %d, body %s", rec.Code, rec.Body)
	}
	var out storeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	check := hn.do(http.MethodHead, "/api/v1/secrets/"+out.ID, "")
	opened := hn.do(http.MethodPost, "/api/v1/secrets/"+out.ID+"/open", "{}")
	for _, body := range []string{rec.Body.String(), check.Body.String(), opened.Body.String()} {
		for _, leak := range []string{"anna", "private-mail"} {
			if strings.Contains(body, leak) {
				t.Errorf("answer %s contains %q", body, leak)
			}
		}
	}
}

func TestConfigReportsTheMail(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		opt  func(*Config)
		want string
	}{
		{name: "no notifier", opt: func(*Config) {}, want: `"notifyMail":false`},
		{name: "notifier without a relay", opt: withNotifier(&fakeNotifier{noMail: true}), want: `"notifyMail":false`},
		{name: "notifier with a relay", opt: withNotifier(&fakeNotifier{}), want: `"notifyMail":true`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := newHarness(t, tc.opt).do(http.MethodGet, "/api/v1/config", "")
			if !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("config body = %s, want it to hold %s", rec.Body, tc.want)
			}
		})
	}
}

func TestFailedStoreLeavesNoMailAddressBehind(t *testing.T) {
	t.Parallel()

	v := &putFailVault{targets: map[string]string{}}
	hn := newHarness(t, withNotifier(&fakeNotifier{}), func(c *Config) { v.Vault = c.Vault; c.Vault = v })
	rec := hn.do(http.MethodPost, "/api/v1/secrets", mailBody(reader))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.targets) != 0 {
		t.Errorf("%d targets left after a failed store, want 0", len(v.targets))
	}
}

// recordingSender stands in for the relay.
type recordingSender struct {
	mu   sync.Mutex
	sent []string
	to   []string
}

func (r *recordingSender) Send(_ context.Context, _, to string, msg []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, string(msg))
	r.to = append(r.to, to)
	return nil
}

// testMailBudget is a mail budget over an in process counter store.
func testMailBudget(t *testing.T, st notify.BudgetStore) *notify.MailBudget {
	t.Helper()
	b, err := notify.NewMailBudget(st, [notify.BudgetKeyBytes]byte{1, 2, 3}, 0)
	if err != nil {
		t.Fatalf("NewMailBudget() error = %v", err)
	}
	return b
}

// downCounters is a counter store that cannot be reached.
// It counts the draws, so a test can tell that the budget was asked.
type downCounters struct {
	calls atomic.Int64
}

func (d *downCounters) Incr(context.Context, string, time.Duration) (int64, error) {
	d.calls.Add(1)
	return 0, errors.New("connection refused")
}

// With the counter store down the secret is still created and opened, and no
// mail goes out: the budget fails closed for the mail alone.
func TestSecretStillCreatedWhenTheMailBudgetIsDown(t *testing.T) {
	t.Parallel()

	snd := &recordingSender{}
	down := &downCounters{}
	n := notify.New(notify.Config{
		Mail:  &notify.Mail{Sender: snd, From: "noreply@burnlink.example", Site: "burnlink.example", Budget: testMailBudget(t, down)},
		Sleep: func(context.Context, time.Duration) error { return nil },
	})
	hn := newHarness(t, withNotifier(n))

	rec := hn.do(http.MethodPost, "/api/v1/secrets", mailBody(reader))
	if rec.Code != http.StatusCreated {
		t.Fatalf("store = %d, body %s", rec.Code, rec.Body)
	}
	var stored storeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &stored); err != nil {
		t.Fatal(err)
	}
	if rec := hn.do(http.MethodPost, "/api/v1/secrets/"+stored.ID+"/open", "{}"); rec.Code != http.StatusOK {
		t.Fatalf("open = %d, body %s", rec.Code, rec.Body)
	}
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	snd.mu.Lock()
	defer snd.mu.Unlock()
	if len(snd.sent) != 0 {
		t.Errorf("mails = %d, want 0 with the budget down", len(snd.sent))
	}
	if down.calls.Load() == 0 {
		t.Error("the budget was never asked, so zero mails proves nothing")
	}
}

// TestMailCarriesNoPayload runs the whole path with the real notifier: store
// a secret with an address, open it, and read the one mail that goes out.
func TestMailCarriesNoPayload(t *testing.T) {
	t.Parallel()

	const plain = "tops3cret-payload-0123456789"
	ciphertext := base64.StdEncoding.EncodeToString([]byte(plain))

	snd := &recordingSender{}
	var logs lockedBuffer
	n := notify.New(notify.Config{
		Logger: newTestLogger(&logs),
		Mail:   &notify.Mail{Sender: snd, From: "noreply@burnlink.example", Site: "burnlink.example", Budget: testMailBudget(t, memstore.New())},
		Sleep:  func(context.Context, time.Duration) error { return nil },
	})
	hn := newHarness(t, withNotifier(n), func(c *Config) { c.MaxBytes = 64 })

	rec := hn.do(http.MethodPost, "/api/v1/secrets", `{"ciphertext":"`+ciphertext+`","notifyMail":`+jsonString(reader)+`}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("store = %d, body %s", rec.Code, rec.Body)
	}
	var stored storeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &stored); err != nil {
		t.Fatal(err)
	}
	if rec := hn.do(http.MethodPost, "/api/v1/secrets/"+stored.ID+"/open", "{}"); rec.Code != http.StatusOK {
		t.Fatalf("open = %d, body %s", rec.Code, rec.Body)
	}
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	snd.mu.Lock()
	defer snd.mu.Unlock()
	if len(snd.sent) != 1 || snd.to[0] != reader {
		t.Fatalf("mails = %d to %v, want 1 to the address", len(snd.sent), snd.to)
	}
	msg := snd.sent[0]
	if !strings.Contains(msg, "Link id: "+stored.ID) || !strings.Contains(msg, "Opened at: 2026-01-01T00:00:00Z") {
		t.Errorf("message lacks the id or the time:\n%s", msg)
	}
	for _, leak := range []string{plain, ciphertext, "/s/", "#", "http://", "https://", "127.0.0.1", "192.0.2."} {
		if strings.Contains(msg, leak) {
			t.Errorf("message contains %q:\n%s", leak, msg)
		}
	}
	for _, leak := range []string{"anna", "private-mail", stored.ID} {
		if strings.Contains(logs.String(), leak) {
			t.Errorf("log contains %q:\n%s", leak, logs.String())
		}
	}
}

// The reader's address and every header of the opening request stay out of
// the mail: the open request carries them and the handler passes on only the
// id and the time.
func TestMailHoldsNothingOfTheReader(t *testing.T) {
	t.Parallel()

	snd := &recordingSender{}
	n := notify.New(notify.Config{
		Mail:  &notify.Mail{Sender: snd, From: "noreply@burnlink.example", Site: "burnlink.example", Budget: testMailBudget(t, memstore.New())},
		Sleep: func(context.Context, time.Duration) error { return nil },
	})
	hn := newHarness(t, withNotifier(n))
	id := hn.put(mailBody(reader))
	rec := hn.do(http.MethodPost, "/api/v1/secrets/"+id+"/open", "{}",
		remote("198.51.100.77:4711"),
		header("User-Agent", "ReaderBrowser/9.9"),
		header("X-Forwarded-For", "203.0.113.5"),
		header("Referer", "https://reader.example/page"),
		header("Accept-Language", "fi-FI"),
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("open = %d, body %s", rec.Code, rec.Body)
	}
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	snd.mu.Lock()
	defer snd.mu.Unlock()
	if len(snd.sent) != 1 {
		t.Fatalf("mails = %d, want 1", len(snd.sent))
	}
	for _, leak := range []string{"198.51.100.77", "ReaderBrowser", "203.0.113.5", "reader.example", "fi-FI"} {
		if strings.Contains(snd.sent[0], leak) {
			t.Errorf("message contains %q", leak)
		}
	}
}

// Without a relay the real notifier refuses the address at store time, so no
// address is ever kept that nothing would send to.
func TestRealNotifierWithoutRelayKeepsNoAddress(t *testing.T) {
	t.Parallel()

	hn := newHarness(t, withNotifier(notify.New(notify.Config{})))
	rec := hn.do(http.MethodPost, "/api/v1/secrets", mailBody(reader))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body %s", rec.Code, rec.Body)
	}
	if hn.puts.Load() != 0 {
		t.Errorf("a refused request stored %d keys, want 0", hn.puts.Load())
	}
}
