// SPDX-License-Identifier: Apache-2.0

package metrics_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/metrics"
)

func scrape(t *testing.T, m *metrics.Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), "GET", "/metrics", nil))
	return rec.Body.String()
}

func TestSecretCounters(t *testing.T) {
	t.Parallel()

	m := metrics.New()
	m.SecretCreated()
	m.SecretCreated()
	m.SecretOpened(metrics.OpenServed)
	m.SecretOpened(metrics.OpenUnavailable)
	m.SecretOpened("anything else")
	out := scrape(t, m)
	for _, want := range []string{
		"burnlink_secrets_created_total 2",
		`burnlink_secrets_opened_total{result="served"} 1`,
		`burnlink_secrets_opened_total{result="unavailable"} 2`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the metrics lack %q", want)
		}
	}
}

func TestBothResultsExistFromTheStart(t *testing.T) {
	t.Parallel()

	out := scrape(t, metrics.New())
	for _, want := range []string{`burnlink_secrets_opened_total{result="served"} 0`, `burnlink_secrets_opened_total{result="unavailable"} 0`} {
		if !strings.Contains(out, want) {
			t.Errorf("the metrics lack %q", want)
		}
	}
}

func TestNotificationSeries(t *testing.T) {
	t.Parallel()

	m := metrics.New()
	out := scrape(t, m)
	for _, channel := range []string{"webhook", "mail"} {
		for _, result := range []string{"sent", "failed", "dropped"} {
			want := `burnlink_notifications_total{channel="` + channel + `",result="` + result + `"} 0`
			if !strings.Contains(out, want) {
				t.Errorf("the metrics lack %q from the start", want)
			}
		}
	}
	m.Notification("mail", metrics.NotificationSent)
	if want := `burnlink_notifications_total{channel="mail",result="sent"} 1`; !strings.Contains(scrape(t, m), want) {
		t.Errorf("the metrics lack %q", want)
	}
}

func TestObserveKeepsTheMethodLabelBounded(t *testing.T) {
	t.Parallel()

	m := metrics.New()
	for _, route := range []string{"/api/v1/config", "/v1/config"} {
		m.Observe("GET", route, 200, time.Millisecond)
	}
	m.Observe("BREW", "unmatched", 404, time.Millisecond)
	out := scrape(t, m)
	for _, route := range []string{"/api/v1/config", "/v1/config"} {
		if !strings.Contains(out, `burnlink_http_requests_total{method="GET",route="`+route+`",status="200"} 1`) {
			t.Errorf("the request of a known method is not counted below %s", route)
		}
	}
	if !strings.Contains(out, `method="other",route="unmatched",status="404"`) || strings.Contains(out, "BREW") {
		t.Error("an unknown method is not folded into other")
	}
}
