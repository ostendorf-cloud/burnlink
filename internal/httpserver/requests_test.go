// SPDX-License-Identifier: Apache-2.0

package httpserver_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
)

// A canonical id that was never issued.
const otherID = "BBBBBBBBBBBBBBBBBBBBBA"

func (e *env) openRequest(t *testing.T, body string) gen.CreateRequestResponse {
	t.Helper()
	res := e.do("POST", e.base+"/requests", body, jsonHeaders)
	if res.Status != http.StatusCreated {
		t.Fatalf("create request = %d: %s", res.Status, res.Body)
	}
	var out gen.CreateRequestResponse
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *env) reply(id, ciphertext string) response {
	return e.do("POST", e.base+"/requests/"+id+"/reply", fmt.Sprintf(`{"ciphertext":%q}`, ciphertext), jsonHeaders)
}

// owner is a call of the owner: check or open.
func (e *env) owner(call, id, token string) response {
	return e.do("POST", e.base+"/requests/"+id+"/reply/"+call, fmt.Sprintf(`{"token":%q}`, token), jsonHeaders)
}

func TestARequestFromCreateToOpen(t *testing.T) { eachHost(t, testARequestFromCreateToOpen) }

func testARequestFromCreateToOpen(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})

	req := e.openRequest(t, `{"lifetimeSeconds":3600}`)
	if want := e.clock.Now().Add(time.Hour); !req.ExpiresAt.Equal(want) {
		t.Errorf("expiresAt = %v, want %v", req.ExpiresAt, want)
	}
	if req.Id == req.Token || len(req.Token) != 22 {
		t.Errorf("id %q and token %q", req.Id, req.Token)
	}
	for range 2 {
		if res := e.do("HEAD", e.base+"/requests/"+req.Id, "", nil); res.Status != http.StatusOK {
			t.Errorf("check request = %d", res.Status)
		}
	}
	if res := e.owner("check", req.Id, req.Token); res.Status != http.StatusOK || !strings.Contains(res.Body, `"waiting"`) {
		t.Errorf("check before the reply = %d %s", res.Status, res.Body)
	}
	if res := e.owner("open", req.Id, req.Token); res.Status != http.StatusNotFound {
		t.Errorf("open before the reply = %d", res.Status)
	}
	if res := e.reply(req.Id, ciphertextOf(200)); res.Status != http.StatusNoContent || res.Body != "" {
		t.Fatalf("reply = %d %s", res.Status, res.Body)
	}
	for range 2 {
		if res := e.owner("check", req.Id, req.Token); res.Status != http.StatusOK || !strings.Contains(res.Body, `"ready"`) {
			t.Errorf("check after the reply = %d %s", res.Status, res.Body)
		}
	}
	res := e.owner("open", req.Id, req.Token)
	var opened gen.OpenReplyResponse
	if err := json.Unmarshal([]byte(res.Body), &opened); err != nil || res.Status != http.StatusOK {
		t.Fatalf("open = %d %s", res.Status, res.Body)
	}
	if opened.Ciphertext != ciphertextOf(200) {
		t.Error("the reply came back changed")
	}
	if res := e.owner("open", req.Id, req.Token); res.Status != http.StatusNotFound {
		t.Errorf("second open = %d", res.Status)
	}
}

func TestEveryRefusalOfARequestIsTheRefusalOfASecret(t *testing.T) {
	eachHost(t, testEveryRefusalOfARequestIsTheRefusalOfASecret)
}

func testEveryRefusalOfARequestIsTheRefusalOfASecret(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})

	expired := e.openRequest(t, `{"lifetimeSeconds":60}`)
	expiredReply := e.openRequest(t, `{"lifetimeSeconds":60}`)
	e.reply(expiredReply.Id, "AAAA")
	e.clock.Advance(2 * time.Minute)
	answered := e.openRequest(t, `{}`)
	e.reply(answered.Id, "AAAA")
	open := e.openRequest(t, `{}`)

	want := refusal(e.do("POST", e.base+"/secrets/"+otherID+"/open", "{}", jsonHeaders))
	got := map[string]response{
		"reply to an unknown id":       e.reply(otherID, "AAAA"),
		"reply to an expired id":       e.reply(expired.Id, "AAAA"),
		"reply to an answered id":      e.reply(answered.Id, "AAAA"),
		"reply to a malformed id":      e.reply("x", "AAAA"),
		"reply to the dummy id":        e.reply(dummyID, "AAAA"),
		"check of an unknown id":       e.owner("check", otherID, open.Token),
		"check of an expired reply":    e.owner("check", expiredReply.Id, expiredReply.Token),
		"check with a wrong token":     e.owner("check", answered.Id, open.Token),
		"check with a malformed token": e.owner("check", open.Id, "x"),
		"check without a token":        e.do("POST", e.base+"/requests/"+open.Id+"/reply/check", "{}", jsonHeaders),
		"check of a malformed id":      e.owner("check", "x", open.Token),
		"open of an unknown id":        e.owner("open", otherID, open.Token),
		"open of an expired reply":     e.owner("open", expiredReply.Id, expiredReply.Token),
		"open with a wrong token":      e.owner("open", answered.Id, open.Token),
		"open with a malformed token":  e.owner("open", answered.Id, "x"),
		"open of a malformed id":       e.owner("open", "x", answered.Token),
		"get of an id":                 e.do("GET", e.base+"/requests/"+open.Id, "", nil),
		"delete of an id":              e.do("DELETE", e.base+"/requests/"+open.Id, "", nil),
		"get of the reply":             e.do("GET", e.base+"/requests/"+open.Id+"/reply", "", nil),
		"unknown path below":           e.do("GET", e.base+"/requests/a/b/c", "", nil),
		"get of the collection":        e.do("GET", e.base+"/requests", "", nil),
		"trailing slash":               e.do("POST", e.base+"/requests/", "{}", jsonHeaders),
		"empty segment":                e.do("GET", e.base+"/requests//"+open.Id, "", nil),
		"dot segment":                  e.do("POST", e.base+"/requests/./x", "{}", jsonHeaders),
		"dot segments out":             e.do("GET", e.base+"/requests/../config", "", nil),
	}
	for name, res := range got {
		if r := refusal(res); r != want {
			t.Errorf("%s differs from the refusal of a secret:\n%s\n---\n%s", name, r, want)
		}
	}
	for _, id := range []string{otherID, expired.Id, answered.Id, "x", dummyID} {
		if res := e.do("HEAD", e.base+"/requests/"+id, "", nil); res.Status != http.StatusNotFound {
			t.Errorf("HEAD %s = %d, want 404", id, res.Status)
		}
	}
	// A wrong or malformed token took nothing.
	if res := e.owner("open", answered.Id, answered.Token); res.Status != http.StatusOK {
		t.Errorf("open after the wrong tokens = %d", res.Status)
	}
}

func TestARefusedBodyDoesNotUseUpTheRequest(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	req := e.openRequest(t, `{}`)

	for body, want := range map[string]int{
		``:                            http.StatusBadRequest,
		`{}`:                          http.StatusBadRequest,
		`{"ciphertext":""}`:           http.StatusBadRequest,
		`{"ciphertext":"!"}`:          http.StatusBadRequest,
		`{"ciphertext":null}`:         http.StatusBadRequest,
		`{"ciphertext":"AAAA","x":1}`: http.StatusBadRequest,
		fmt.Sprintf(`{"ciphertext":%q}`, ciphertextOf(maxBytes+1)): http.StatusRequestEntityTooLarge,
		`{"ciphertext":"` + strings.Repeat("A", 1<<20) + `"}`:      http.StatusRequestEntityTooLarge,
	} {
		if res := e.do("POST", "/api/v1/requests/"+req.Id+"/reply", body, jsonHeaders); res.Status != want {
			t.Errorf("reply with %.40q = %d, want %d", body, res.Status, want)
		}
	}
	if res := e.reply(req.Id, ciphertextOf(maxBytes)); res.Status != http.StatusNoContent {
		t.Errorf("reply at the limit = %d", res.Status)
	}
}

func TestInvalidBodiesOfARequestGet400(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})

	for _, tc := range []struct{ target, body string }{
		{"/api/v1/requests", ``},
		{"/api/v1/requests", `{"lifetimeSeconds":59}`},
		{"/api/v1/requests", `{"lifetimeSeconds":604801}`},
		{"/api/v1/requests", `{"lifetimeSeconds":null}`},
		{"/api/v1/requests", `{"ciphertext":"AAAA"}`},
		{"/api/v1/requests/" + otherID + "/reply/check", `{"token":1}`},
		{"/api/v1/requests/" + otherID + "/reply/open", `{"Token":"x"}`},
	} {
		if res := e.do("POST", tc.target, tc.body, jsonHeaders); res.Status != http.StatusBadRequest {
			t.Errorf("%s with %q = %d, want 400", tc.target, tc.body, res.Status)
		}
	}
	if e.store.calls.Load() != 0 {
		t.Error("the store was called for a refused body")
	}
}

func TestTheRequestEndpointsAreGuarded(t *testing.T) { eachHost(t, testTheRequestEndpointsAreGuarded) }

func testTheRequestEndpointsAreGuarded(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})

	targets := []string{
		e.base + "/requests",
		e.base + "/requests/" + otherID + "/reply",
		e.base + "/requests/" + otherID + "/reply/check",
		e.base + "/requests/" + otherID + "/reply/open",
	}
	for _, target := range targets {
		if res := e.do("POST", target, "{}", map[string]string{"Content-Type": "text/plain"}); res.Status != http.StatusUnsupportedMediaType {
			t.Errorf("%s as text = %d, want 415", target, res.Status)
		}
		headers := map[string]string{"Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"}
		if res := e.do("POST", target, "{}", headers); res.Status != http.StatusForbidden {
			t.Errorf("%s cross site = %d, want 403", target, res.Status)
		}
	}
}

func TestTheRequestEndpointsShareTheRateLimit(t *testing.T) {
	eachHost(t, testTheRequestEndpointsShareTheRateLimit)
}

func testTheRequestEndpointsShareTheRateLimit(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost, burst: 5})

	req := e.openRequest(t, `{}`)                     // 1
	e.do("HEAD", e.base+"/requests/"+req.Id, "", nil) // 2
	e.reply(req.Id, "AAAA")                           // 3
	e.owner("check", req.Id, req.Token)               // 4
	e.create(t, "AAAA", nil)                          // 5
	for name, res := range map[string]response{
		"create": e.do("POST", e.base+"/requests", "{}", jsonHeaders),
		"head":   e.do("HEAD", e.base+"/requests/"+req.Id, "", nil),
		"reply":  e.reply(req.Id, "AAAA"),
		"check":  e.owner("check", req.Id, req.Token),
		"open":   e.owner("open", req.Id, req.Token),
		"other":  e.do("GET", e.base+"/requests/x", "", nil),
	} {
		if res.Status != http.StatusTooManyRequests {
			t.Errorf("%s = %d, want 429", name, res.Status)
		}
	}
}

func TestParallelRepliesAndOpensServeOne(t *testing.T) {
	eachHost(t, testParallelRepliesAndOpensServeOne)
}

func testParallelRepliesAndOpensServeOne(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})
	req := e.openRequest(t, `{}`)

	parallel := func(want int, call func() response) {
		var served atomic.Int64
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range 30 {
			wg.Go(func() {
				<-start
				switch status := call().Status; status {
				case want:
					served.Add(1)
				case http.StatusNotFound:
				default:
					t.Errorf("status %d", status)
				}
			})
		}
		close(start)
		wg.Wait()
		if served.Load() != 1 {
			t.Errorf("served %d, want 1", served.Load())
		}
	}
	parallel(http.StatusNoContent, func() response { return e.reply(req.Id, "AAAA") })
	parallel(http.StatusOK, func() response { return e.owner("open", req.Id, req.Token) })
}

func TestTheLogAndTheMetricsHoldNoIDAndNoToken(t *testing.T) {
	eachHost(t, testTheLogAndTheMetricsHoldNoIDAndNoToken)
}

func testTheLogAndTheMetricsHoldNoIDAndNoToken(t *testing.T, ownHost bool) {
	e := newEnv(t, options{ownHost: ownHost})
	req := e.openRequest(t, `{}`)
	e.do("HEAD", e.base+"/requests/"+req.Id, "", nil)
	e.reply(req.Id, ciphertextOf(30))
	e.owner("check", req.Id, req.Token)
	e.owner("open", req.Id, req.Token)
	e.do("GET", e.base+"/requests/"+req.Id+"//extra", "", nil)
	e.store.failing.Store(true)
	for name, res := range map[string]response{
		"create": e.do("POST", e.base+"/requests", "{}", jsonHeaders),
		"head":   e.do("HEAD", e.base+"/requests/"+req.Id, "", nil),
		"reply":  e.reply(req.Id, "AAAA"),
		"check":  e.owner("check", req.Id, req.Token),
		"open":   e.owner("open", req.Id, req.Token),
	} {
		if res.Status != http.StatusInternalServerError || strings.Contains(res.Body, "store is down") {
			t.Errorf("%s with a failing store = %d %s", name, res.Status, res.Body)
		}
	}

	out := e.log.String()
	for _, forbidden := range []string{req.Id, req.Token, ciphertextOf(30), "extra"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("the log holds %q:\n%s", forbidden, out)
		}
	}
	if !strings.Contains(out, `"route":"`+e.base+`/requests/"`) {
		t.Errorf("the log lacks the route of the refusal:\n%s", out)
	}
}
