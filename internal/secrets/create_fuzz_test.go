// SPDX-License-Identifier: Apache-2.0

package secrets_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/ratelimit"
	"github.com/ostendorf-cloud/burnlink/internal/secrets"
)

type recordingVault struct{ puts [][]byte }

func (v *recordingVault) Put(_ context.Context, _ string, ciphertext []byte, ttl time.Duration) error {
	if ttl < time.Minute || ttl > 7*24*time.Hour {
		panic("a lifetime outside the bounds was stored")
	}
	if len(ciphertext) == 0 || len(ciphertext) > 4096 {
		panic("a ciphertext outside the limits was stored")
	}
	v.puts = append(v.puts, ciphertext)
	return nil
}

func (*recordingVault) Take(context.Context, string) ([]byte, error) { return nil, nil }
func (*recordingVault) Exists(context.Context, string) (bool, error) { return false, nil }

// FuzzCreateBody sends any body to the create endpoint. The answer is one of the documented
// statuses, a stored secret always respects the limits, and nothing panics.
func FuzzCreateBody(f *testing.F) {
	for _, seed := range []string{
		`{"ciphertext":"AAAA"}`,
		`{"ciphertext":"AAAA","lifetimeSeconds":3600}`,
		`{"ciphertext":"AAAA","lifetimeSeconds":9223372036854775807}`,
		`{"ciphertext":""}`,
		`{"ciphertext":"AAAA"}{"ciphertext":"AAAA"}`,
		`{"ciphertext":"AAAA","notifyUrl":"x"}`,
		`[]`, `null`, `{`, ``, `{"ciphertext":null}`, `{"ciphertext":1}`,
		`{"ciphertext":"AAAA","lifetimeSeconds":null}`,
		`{"Ciphertext":"AAAA"}`,
		`{"ciphertext":"AAAA"`, `{"ciphertext":"AAAA"]`, `{"ciphertext":"AAAA",}`,
		`{"ciphertext":"AAAA","notify":{}}`,
		`{"ciphertext":"AAAA","notify":null}`,
		`{"ciphertext":"AAAA","notify":{"webhook":{"url":"https://hooks.example.com/x","secret":"whsec_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","label":"x"}}}`,
		`{"ciphertext":"AAAA","notify":{"mail":{"address":"me@example.com"}}}`,
		`{"ciphertext":"AAAA","notify":{"mail":{"address":"me@example.com","x":1}}}`,
		`{"ciphertext":"AAAA","notify":{"webhook":{"URL":"https://a.example"}}}`,
		`{"ciphertext":"AAAA","notify":{"webhook":[]}}`,
	} {
		f.Add([]byte(seed))
	}
	vault := &recordingVault{}
	// The same endpoint on the host of the page and on a host of its own.
	servers := map[string]http.Handler{}
	for target, ownHost := range map[string]bool{"/api/v1/secrets": false, "/v1/secrets": true} {
		h, err := secrets.New(secrets.Config{
			OwnHost: ownHost, Vault: vault, Inbox: &recordingInbox{}, MaxBytes: 4096, LifetimeMin: time.Minute, LifetimeMax: 7 * 24 * time.Hour, LifetimeDefault: 24 * time.Hour,
			Limiter: ratelimit.New(1_000_000, time.Minute, 0, nil), ClientIP: ratelimit.NewResolver(nil),
			Build: gen.Version{Version: "x"},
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
			req := httptest.NewRequestWithContext(context.Background(), "POST", target, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			switch rec.Code {
			case http.StatusCreated:
				var out gen.CreateSecretResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !secrets.ValidID(out.Id) {
					t.Fatalf("a 201 without a valid id: %q", rec.Body.String())
				}
			case http.StatusBadRequest, http.StatusRequestEntityTooLarge:
			default:
				t.Fatalf("status %d for %q", rec.Code, body)
			}
		}
	})
}
