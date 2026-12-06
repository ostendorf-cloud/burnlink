// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package secrets

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"
)

// fakeRecorder keeps what it was told, in order, as "created/<kind>" and
// "opened/<result>".
type fakeRecorder struct {
	mu  sync.Mutex
	got []string
}

func (f *fakeRecorder) SecretCreated(kind string)  { f.add("created/" + kind) }
func (f *fakeRecorder) SecretOpened(result string) { f.add("opened/" + result) }

func (f *fakeRecorder) add(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, s)
}

func (f *fakeRecorder) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.got)
}

func withMetrics(r Recorder) func(*Config) { return func(c *Config) { c.Metrics = r } }

func TestStoreCountsEachKindOfSecret(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		body string
		want []string
	}{
		{name: "without a notification", body: `{"ciphertext":"` + b64 + `"}`, want: []string{"created/none"}},
		{name: "with a webhook", body: notifyBody(hook), want: []string{"created/webhook"}},
		{name: "with a mail", body: mailBody("anna@example.org"), want: []string{"created/mail"}},
		{name: "refused body counts nothing", body: `{"ciphertext":"%%%"}`},
		{name: "refused target counts nothing", body: notifyBody("http://hooks.example.com/x")},
		{name: "refused mail counts nothing", body: mailBody("not an address")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := &fakeRecorder{}
			hn := newHarness(t, withNotifier(&fakeNotifier{}), withMetrics(rec))
			hn.do(http.MethodPost, "/api/v1/secrets", tc.body)
			if got := rec.recorded(); !slices.Equal(got, tc.want) {
				t.Errorf("recorded = %v, want %v", got, tc.want)
			}
		})
	}
}

// putFailsVault fails to store a secret.
type putFailsVault struct{ Vault }

func (putFailsVault) Put(context.Context, string, []byte, time.Duration) error {
	return errors.New("store down")
}

func TestFailedStoreCountsNothing(t *testing.T) {
	t.Parallel()

	rec := &fakeRecorder{}
	hn := newHarness(t, withMetrics(rec), func(c *Config) { c.Vault = putFailsVault{c.Vault} })
	rec2 := hn.do(http.MethodPost, "/api/v1/secrets", `{"ciphertext":"`+b64+`"}`)
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec2.Code)
	}
	if got := rec.recorded(); len(got) != 0 {
		t.Errorf("recorded = %v, want none", got)
	}
}

// takeFailsVault fails to take a secret.
type takeFailsVault struct{ Vault }

func (takeFailsVault) Take(context.Context, string) ([]byte, error) {
	return nil, errors.New("store down")
}

func TestOpenCountsServedAndUnavailable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		// run sends the requests after the harness exists.
		run  func(hn *harness)
		want []string
	}{
		{
			name: "served once",
			run: func(hn *harness) {
				hn.do(http.MethodPost, "/api/v1/secrets/"+hn.put(`{"ciphertext":"`+b64+`"}`)+"/open", "")
			},
			want: []string{"created/none", "opened/served"},
		},
		{
			name: "second open is unavailable",
			run: func(hn *harness) {
				id := hn.put(`{"ciphertext":"` + b64 + `"}`)
				hn.do(http.MethodPost, "/api/v1/secrets/"+id+"/open", "")
				hn.do(http.MethodPost, "/api/v1/secrets/"+id+"/open", "")
			},
			want: []string{"created/none", "opened/served", "opened/unavailable"},
		},
		{
			name: "unknown id is unavailable",
			run: func(hn *harness) {
				hn.do(http.MethodPost, "/api/v1/secrets/AAAAAAAAAAAAAAAAAAAAAA/open", "")
			},
			want: []string{"opened/unavailable"},
		},
		{
			name: "malformed id is unavailable",
			run: func(hn *harness) {
				hn.do(http.MethodPost, "/api/v1/secrets/not-an-id/open", "")
			},
			want: []string{"opened/unavailable"},
		},
		{
			name: "expired secret is unavailable",
			run: func(hn *harness) {
				id := hn.put(`{"ciphertext":"` + b64 + `","lifetimeSeconds":60}`)
				*hn.now = hn.now.Add(2 * time.Minute)
				hn.do(http.MethodPost, "/api/v1/secrets/"+id+"/open", "")
			},
			want: []string{"created/none", "opened/unavailable"},
		},
		{
			name: "check never counts",
			run: func(hn *harness) {
				hn.do(http.MethodHead, "/api/v1/secrets/"+hn.put(`{"ciphertext":"`+b64+`"}`), "")
			},
			want: []string{"created/none"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := &fakeRecorder{}
			hn := newHarness(t, withMetrics(rec))
			tc.run(hn)
			if got := rec.recorded(); !slices.Equal(got, tc.want) {
				t.Errorf("recorded = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOpenStoreFailureIsNotARefusal(t *testing.T) {
	t.Parallel()

	rec := &fakeRecorder{}
	hn := newHarness(t, withMetrics(rec), func(c *Config) { c.Vault = takeFailsVault{c.Vault} })
	got := hn.do(http.MethodPost, "/api/v1/secrets/AAAAAAAAAAAAAAAAAAAAAA/open", "")
	if got.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", got.Code)
	}
	if want := []string{"opened/error"}; !slices.Equal(rec.recorded(), want) {
		t.Errorf("recorded = %v, want %v", rec.recorded(), want)
	}
}

func TestNoRecorderIsFine(t *testing.T) {
	t.Parallel()

	hn := newHarness(t)
	id := hn.put(`{"ciphertext":"` + b64 + `"}`)
	if rec := hn.do(http.MethodPost, "/api/v1/secrets/"+id+"/open", ""); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}
