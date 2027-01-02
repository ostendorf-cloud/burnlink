// SPDX-License-Identifier: Apache-2.0

package secrets_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/ratelimit"
	"github.com/ostendorf-cloud/burnlink/internal/secrets"
)

type recordingInbox struct{ replies int }

func (*recordingInbox) Create(context.Context, string, []byte, time.Duration) error { return nil }
func (*recordingInbox) IsOpen(context.Context, string) (bool, error)                { return true, nil }

func (*recordingInbox) Check(context.Context, string, []byte) (bool, error) { return false, nil }

func (*recordingInbox) Take(context.Context, string, []byte) ([]byte, error) { return nil, nil }

func (i *recordingInbox) Reply(_ context.Context, _ string, reply []byte) error {
	if len(reply) == 0 || len(reply) > 4096 {
		panic("a reply outside the limits was stored")
	}
	i.replies++
	return nil
}

// FuzzReplyBody sends any body to the reply endpoint. The answer is one of the documented
// statuses, only an accepted body takes the request, and nothing panics.
func FuzzReplyBody(f *testing.F) {
	for _, seed := range []string{
		`{"ciphertext":"AAAA"}`,
		`{"ciphertext":""}`,
		`{"ciphertext":"AAAA","lifetimeSeconds":3600}`,
		`{"ciphertext":"AAAA"}{"ciphertext":"AAAA"}`,
		`[]`, `null`, `{`, ``, `{"ciphertext":null}`, `{"ciphertext":1}`,
		`{"Ciphertext":"AAAA"}`,
		`{"ciphertext":"AAAA"`, `{"ciphertext":"AAAA",}`,
	} {
		f.Add([]byte(seed))
	}
	inbox := &recordingInbox{}
	// The same endpoint on the host of the page and on a host of its own.
	servers := map[string]http.Handler{}
	for target, ownHost := range map[string]bool{"/api/v1/requests/BBBBBBBBBBBBBBBBBBBBBA/reply": false, "/v1/requests/BBBBBBBBBBBBBBBBBBBBBA/reply": true} {
		h, err := secrets.New(secrets.Config{
			OwnHost: ownHost, Vault: &recordingVault{}, Inbox: inbox, MaxBytes: 4096,
			LifetimeMin: time.Minute, LifetimeMax: time.Hour, LifetimeDefault: time.Hour,
			Limiter: ratelimit.New(1_000_000, time.Minute, 0, nil), ClientIP: ratelimit.NewResolver(nil),
		})
		if err != nil {
			f.Fatal(err)
		}
		mux := http.NewServeMux()
		h.Register(mux)
		servers[target] = mux
	}

	f.Fuzz(func(t *testing.T, body []byte) {
		for target, server := range servers {
			before := inbox.replies
			req := httptest.NewRequestWithContext(context.Background(), "POST",
				target, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			switch rec.Code {
			case http.StatusNoContent:
			case http.StatusBadRequest, http.StatusRequestEntityTooLarge:
				if inbox.replies != before {
					t.Fatalf("a refused body took the request: %q", body)
				}
			default:
				t.Fatalf("status %d for %q", rec.Code, body)
			}
		}
	})
}
