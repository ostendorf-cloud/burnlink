// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestScrapeShowsBusinessAndHTTPMetrics drives the real public handler and
// reads the metrics the metrics listener would serve. The routes are patterns,
// never the concrete path, so a secret id never reaches a label.
func TestScrapeShowsBusinessAndHTTPMetrics(t *testing.T) {
	in := newInstruments()
	handler, err := buildInstrumentedHandler(testLogger(), testConfig(t), testVault(), in)
	if err != nil {
		t.Fatalf("buildInstrumentedHandler() error = %v", err)
	}
	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	created := do(http.MethodPost, "/api/v1/secrets", `{"ciphertext":"c2VjcmV0"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/secrets = %d, body %s", created.Code, created.Body)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding the id: %v", err)
	}
	for _, want := range []int{http.StatusOK, http.StatusNotFound} {
		if rec := do(http.MethodPost, "/api/v1/secrets/"+out.ID+"/open", "{}"); rec.Code != want {
			t.Fatalf("open = %d, want %d", rec.Code, want)
		}
	}
	do(http.MethodGet, "/s/"+out.ID, "")

	scrape := httptest.NewRecorder()
	in.scrape.ServeHTTP(scrape, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	body := scrape.Body.String()

	for _, want := range []string{
		`burnlink_secrets_created_total{notify="none"} 1`,
		`burnlink_secrets_opened_total{result="served"} 1`,
		`burnlink_secrets_opened_total{result="unavailable"} 1`,
		`http_requests_total{method="POST",route="POST /api/v1/secrets",status="201"} 1`,
		`http_requests_total{method="POST",route="POST /api/v1/secrets/{id}/open",status="200"} 1`,
		`http_requests_total{method="POST",route="POST /api/v1/secrets/{id}/open",status="404"} 1`,
		`http_requests_total{method="GET",route="GET /s/{id}",status="200"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("scrape lacks %s", want)
		}
	}
	if strings.Contains(body, out.ID) {
		t.Errorf("scrape holds the secret id %q", out.ID)
	}
}
