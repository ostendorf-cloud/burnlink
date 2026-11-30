// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testKeyText is 32 bytes, 0x01 to 0x20, in base64. It is not a real key. It is built at run
// time, so a secret scanner finds no literal to flag.
var testKeyText = func() string {
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i + 1)
	}
	return base64.StdEncoding.EncodeToString(b)
}()

// testRedeemedAt is the time the golden vector below was made for.
var testRedeemedAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func mustKey(t *testing.T) SigningKey {
	t.Helper()
	k, err := ParseSigningKey(testKeyText)
	if err != nil {
		t.Fatalf("ParseSigningKey() error = %v", err)
	}
	return k
}

// receiverVerifies is the receiver's side, written from the specification and
// not from sign: it recomputes the HMAC over what a request carried and
// compares in constant time. It also applies the replay window.
func receiverVerifies(t *testing.T, key []byte, h http.Header, body []byte, now time.Time, tolerance time.Duration) bool {
	t.Helper()
	id := h.Get("webhook-id")
	ts := h.Get("webhook-timestamp")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	if d := now.Sub(time.Unix(sec, 0)); d > tolerance || d < -tolerance {
		return false
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + ts + "."))
	mac.Write(body)
	want := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	for sig := range strings.FieldsSeq(h.Get("webhook-signature")) {
		if hmac.Equal([]byte(sig), []byte(want)) {
			return true
		}
	}
	return false
}

// sendSigned redeems one link through the real send path with key and returns
// the requests the transport saw.
func sendSigned(t *testing.T, key SigningKey, now func() time.Time, answers ...func(*http.Request) (*http.Response, error)) []sent {
	t.Helper()
	ft := &fakeTransport{answers: answers}
	n := New(Config{Transport: ft, Sleep: (&waits{}).sleep, WebhookSigningKey: key, Now: now})
	n.Notify(t.Context(), "id22", testRedeemedAt, target)
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	return ft.requests()
}

func TestParseSigningKey(t *testing.T) {
	t.Parallel()

	b64 := base64.StdEncoding.EncodeToString
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "base64", raw: testKeyText},
		{name: "with the whsec prefix", raw: "whsec_" + testKeyText},
		{name: "shortest", raw: b64(bytes.Repeat([]byte{7}, 24))},
		{name: "longest", raw: b64(bytes.Repeat([]byte{7}, 64))},
		{name: "too short", raw: b64(bytes.Repeat([]byte{7}, 23)), wantErr: true},
		{name: "too long", raw: b64(bytes.Repeat([]byte{7}, 65)), wantErr: true},
		{name: "all zero", raw: b64(make([]byte, 32)), wantErr: true},
		{name: "not base64", raw: "not base64 at all, not base64 at all!", wantErr: true},
		{name: "unpadded", raw: strings.TrimRight(testKeyText, "="), wantErr: true},
		{name: "empty", raw: "", wantErr: true},
		{name: "only the prefix", raw: "whsec_", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			k, err := ParseSigningKey(tc.raw)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidSigningKey) {
					t.Fatalf("ParseSigningKey() error = %v, want ErrInvalidSigningKey", err)
				}
				if k.IsSet() {
					t.Error("IsSet() = true after an error")
				}
				if strings.Contains(err.Error(), tc.raw) && tc.raw != "" {
					t.Errorf("error %q carries the value", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSigningKey() error = %v", err)
			}
			if !k.IsSet() {
				t.Error("IsSet() = false for a valid key")
			}
		})
	}
}

func TestSigningKeyIsNeverPrinted(t *testing.T) {
	t.Parallel()

	k := mustKey(t)
	raw := base64.StdEncoding.EncodeToString([]byte{1, 2, 3})
	for _, got := range []string{
		fmt.Sprintf("%v", k), fmt.Sprintf("%+v", k), fmt.Sprint(k), fmt.Sprintf("%#v", k),
		fmt.Sprintf("%v", &k), fmt.Sprintf("%+v", struct{ K SigningKey }{k}), fmt.Sprintf("%#v", struct{ K SigningKey }{k}),
	} {
		for _, secret := range []string{testKeyText, "AQIDBAUG", raw, "[1 2 3 4"} {
			if strings.Contains(got, secret) {
				t.Errorf("%q contains the key", got)
			}
		}
	}

	// The integer verbs print a byte slice element by element, so they need
	// their own check. The leak is the rendering of the first key bytes under
	// the same verb, without the brackets.
	type holder struct{ K SigningKey }
	keyBytes := make([]byte, 32)
	for i := range keyBytes {
		keyBytes[i] = byte(i + 1)
	}
	for _, verb := range []string{"%d", "%o", "%b", "%c", "%U", "%x", "%X", "%q", "%t", "%e", "%p"} {
		leak := strings.Trim(fmt.Sprintf(verb, keyBytes[:8]), "[]")
		for name, got := range map[string]string{
			"key":            fmt.Sprintf(verb, k),
			"pointer":        fmt.Sprintf(verb, &k),
			"struct":         fmt.Sprintf(verb, holder{k}),
			"slice of keys":  fmt.Sprintf(verb, []SigningKey{k}),
			"pointer struct": fmt.Sprintf(verb, &holder{k}),
		} {
			if strings.Contains(got, leak) {
				t.Errorf("%s under %s = %q, contains the key bytes", name, verb, got)
			}
		}
	}
	if got, want := fmt.Sprintf("%d", k), k.String(); got != want {
		t.Errorf("%%d of the key = %q, want %q", got, want)
	}

	var logs bytes.Buffer
	slog.New(slog.NewTextHandler(&logs, nil)).Info("x", "key", k)
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("x", "key", k)
	if strings.Contains(logs.String(), "AQIDBAUG") || strings.Contains(logs.String(), "1 2 3 4") {
		t.Errorf("log line %q contains the key", logs.String())
	}
}

// TestSignatureGoldenVector pins the wire format against a value made outside
// this code: HMAC-SHA256 over "id22.1767323045.<body>" with the bytes 0x01 to
// 0x20, from openssl dgst -sha256 -mac HMAC -macopt hexkey:...
func TestSignatureGoldenVector(t *testing.T) {
	t.Parallel()

	now := func() time.Time { return time.Unix(1767323045, 0) }
	got := sendSigned(t, mustKey(t), now, status(204))
	if len(got) != 1 {
		t.Fatalf("%d requests, want 1", len(got))
	}
	if want := `{"id":"id22","redeemedAt":"2026-01-02T03:04:05Z"}`; string(got[0].body) != want {
		t.Fatalf("body = %s, want %s", got[0].body, want)
	}
	for name, want := range map[string]string{
		"Webhook-Id":        "id22",
		"Webhook-Timestamp": "1767323045",
		"Webhook-Signature": "v1,Gvn8c4x6SJXXWllPRVc7/8MmQHn5dIHT+0n/n7sP9j4=",
	} {
		if v := got[0].header.Get(name); v != want {
			t.Errorf("%s = %q, want %q", name, v, want)
		}
	}
}

// TestSignedRequestVerifiesAndBreaksOnChange sends through Notify and checks
// the request on the receiver's side. A changed body, a changed send time, a
// changed id, a wrong key and a stale request each fail.
func TestSignedRequestVerifiesAndBreaksOnChange(t *testing.T) {
	t.Parallel()

	sendTime := time.Date(2026, 1, 2, 3, 4, 6, 0, time.UTC)
	got := sendSigned(t, mustKey(t), func() time.Time { return sendTime }, status(204))
	if len(got) != 1 {
		t.Fatalf("%d requests, want 1", len(got))
	}
	req := got[0]
	key, err := base64.StdEncoding.DecodeString(testKeyText)
	if err != nil {
		t.Fatal(err)
	}
	const tolerance = 5 * time.Minute

	cases := []struct {
		name   string
		mutate func(h http.Header, body []byte) []byte
		now    time.Time
		key    []byte
		want   bool
	}{
		{name: "untouched verifies", now: sendTime.Add(time.Second), want: true},
		{
			name: "changed body",
			mutate: func(_ http.Header, body []byte) []byte {
				return bytes.Replace(body, []byte("id22"), []byte("id23"), 1)
			},
			now: sendTime,
		},
		{
			name: "changed send time",
			mutate: func(h http.Header, body []byte) []byte {
				h.Set("webhook-timestamp", strconv.FormatInt(sendTime.Unix()+1, 10))
				return body
			},
			now: sendTime,
		},
		{
			name: "changed id",
			mutate: func(h http.Header, body []byte) []byte {
				h.Set("webhook-id", "other")
				return body
			},
			now: sendTime,
		},
		{
			name: "changed signature",
			mutate: func(h http.Header, body []byte) []byte {
				h.Set("webhook-signature", "v1,"+base64.StdEncoding.EncodeToString(make([]byte, 32)))
				return body
			},
			now: sendTime,
		},
		{name: "wrong key", now: sendTime, key: bytes.Repeat([]byte{9}, 32)},
		{name: "replayed after the window", now: sendTime.Add(tolerance + time.Second)},
		{name: "replayed inside the window", now: sendTime.Add(tolerance - time.Second), want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := req.header.Clone()
			body := bytes.Clone(req.body)
			if tc.mutate != nil {
				body = tc.mutate(h, body)
			}
			k := key
			if tc.key != nil {
				k = tc.key
			}
			if got := receiverVerifies(t, k, h, body, tc.now, tolerance); got != tc.want {
				t.Errorf("verifies = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestRetryIsSignedAfresh pins that each attempt carries its own send time and
// a signature that verifies for it.
func TestRetryIsSignedAfresh(t *testing.T) {
	t.Parallel()

	clock := time.Date(2026, 1, 2, 3, 4, 6, 0, time.UTC)
	now := func() time.Time {
		clock = clock.Add(time.Second)
		return clock
	}
	got := sendSigned(t, mustKey(t), now, status(503), status(204))
	if len(got) != 2 {
		t.Fatalf("%d requests, want 2", len(got))
	}
	key, _ := base64.StdEncoding.DecodeString(testKeyText)
	if got[0].header.Get("Webhook-Timestamp") == got[1].header.Get("Webhook-Timestamp") {
		t.Error("both attempts carry the same send time")
	}
	for i, r := range got {
		sec, err := strconv.ParseInt(r.header.Get("Webhook-Timestamp"), 10, 64)
		if err != nil {
			t.Fatalf("attempt %d: timestamp: %v", i, err)
		}
		if !receiverVerifies(t, key, r.header, r.body, time.Unix(sec, 0), time.Minute) {
			t.Errorf("attempt %d does not verify", i)
		}
	}
}

// TestUnsignedWithoutKey pins the documented choice: no key, no signature
// headers, and the request is still delivered.
func TestUnsignedWithoutKey(t *testing.T) {
	t.Parallel()

	got := sendSigned(t, SigningKey{}, nil, status(204))
	if len(got) != 1 {
		t.Fatalf("%d requests, want 1", len(got))
	}
	for _, name := range []string{"Webhook-Id", "Webhook-Timestamp", "Webhook-Signature"} {
		if v := got[0].header.Values(name); len(v) != 0 {
			t.Errorf("%s = %q, want none", name, v)
		}
	}
}

// TestSigningKeyStaysOutOfEverything proves the key reaches no log line, no
// header other than the signature, no body and no URL, for a delivery that
// succeeds and for one that is given up.
func TestSigningKeyStaysOutOfEverything(t *testing.T) {
	t.Parallel()

	keyBytes, _ := base64.StdEncoding.DecodeString(testKeyText)
	secrets := []string{testKeyText, string(keyBytes), "AQIDBAUG"}
	for name, answers := range map[string][]func(*http.Request) (*http.Response, error){
		"delivered":   {status(204)},
		"given up":    {status(503)},
		"transport":   {failing},
		"4xx refused": {status(400)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ft := &fakeTransport{answers: answers}
			var logs bytes.Buffer
			n := New(Config{Logger: newTestLogger(&logs), Transport: ft, Sleep: (&waits{}).sleep, WebhookSigningKey: mustKey(t)})
			n.Notify(t.Context(), "id22", testRedeemedAt, target)
			if err := n.Close(t.Context()); err != nil {
				t.Fatalf("Close() error = %v", err)
			}
			for _, secret := range secrets {
				if strings.Contains(logs.String(), secret) {
					t.Errorf("log %q carries the key", logs.String())
				}
				for _, r := range ft.requests() {
					if bytes.Contains(r.body, []byte(secret)) || strings.Contains(r.url, secret) {
						t.Errorf("request body or url carries the key")
					}
					for hn, hv := range r.header {
						if strings.Contains(strings.Join(hv, ","), secret) {
							t.Errorf("header %s carries the key", hn)
						}
					}
				}
			}
		})
	}
}

// TestDisabledWebhookWithKeySendsNothing keeps the operator switch stronger
// than the key.
func TestDisabledWebhookWithKeySendsNothing(t *testing.T) {
	t.Parallel()

	ft := &fakeTransport{answers: []func(*http.Request) (*http.Response, error){status(204)}}
	n := New(Config{Transport: ft, WebhookDisabled: true, WebhookSigningKey: mustKey(t)})
	n.Notify(t.Context(), "id22", testRedeemedAt, target)
	if err := n.Close(t.Context()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got := ft.requests(); len(got) != 0 {
		t.Errorf("%d requests left the server, want 0", len(got))
	}
}
