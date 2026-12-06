// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package appmetrics

import (
	"slices"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	govue "github.com/ostendorf-cloud/govue/metrics"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/burnlink/internal/webapp/secrets"
)

const (
	created       = "burnlink_secrets_created_total"
	opened        = "burnlink_secrets_opened_total"
	notifications = "burnlink_notifications_sent_total"
)

// allowedLabels are the only label names a burnlink metric may export.
var allowedLabels = []string{"notify", "result", "channel"}

// family is the metric family called name in reg, or nil.
func family(t *testing.T, reg *prometheus.Registry, name string) *dto.MetricFamily {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather() error = %v", err)
	}
	for _, f := range families {
		if f.GetName() == name {
			return f
		}
	}
	return nil
}

// count is the value of the series name{labels}, or 0 when there is none.
func count(t *testing.T, reg *prometheus.Registry, name string, labels map[string]string) float64 {
	t.Helper()
	f := family(t, reg, name)
	if f == nil {
		return 0
	}
	for _, m := range f.GetMetric() {
		if len(m.GetLabel()) != len(labels) {
			continue
		}
		match := true
		for _, l := range m.GetLabel() {
			if labels[l.GetName()] != l.GetValue() {
				match = false
			}
		}
		if match {
			return m.GetCounter().GetValue()
		}
	}
	return 0
}

func TestSecretCreated(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		kind string
		want string
	}{
		{name: "none", kind: secrets.CreatedNoNotify, want: "none"},
		{name: "webhook", kind: secrets.CreatedWebhook, want: "webhook"},
		{name: "mail", kind: secrets.CreatedMail, want: "mail"},
		{name: "outside the set", kind: "carrier pigeon", want: "other"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			reg := govue.NewRegistry()
			m := New(reg)
			m.SecretCreated(tc.kind)
			m.SecretCreated(tc.kind)
			if got := count(t, reg, created, map[string]string{"notify": tc.want}); got != 2 {
				t.Errorf("%s{notify=%q} = %v, want 2", created, tc.want, got)
			}
		})
	}
}

func TestSecretOpened(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		result string
		want   string
	}{
		{name: "served", result: secrets.OpenServed, want: "served"},
		{name: "unavailable", result: secrets.OpenUnavailable, want: "unavailable"},
		{name: "store failure", result: secrets.OpenFailed, want: "other"},
		{name: "outside the set", result: "gone fishing", want: "other"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			reg := govue.NewRegistry()
			m := New(reg)
			m.SecretOpened(tc.result)
			if got := count(t, reg, opened, map[string]string{"result": tc.want}); got != 1 {
				t.Errorf("%s{result=%q} = %v, want 1", opened, tc.want, got)
			}
		})
	}
}

func TestNotificationSent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		channel string
		result  string
		want    map[string]string
	}{
		{name: "webhook ok", channel: notify.ChannelWebhook, result: notify.ResultOK, want: map[string]string{"channel": "webhook", "result": "ok"}},
		{name: "webhook error", channel: notify.ChannelWebhook, result: notify.ResultError, want: map[string]string{"channel": "webhook", "result": "error"}},
		{name: "webhook refused", channel: notify.ChannelWebhook, result: notify.ResultRefused, want: map[string]string{"channel": "webhook", "result": "refused"}},
		{name: "mail ok", channel: notify.ChannelMail, result: notify.ResultOK, want: map[string]string{"channel": "mail", "result": "ok"}},
		{name: "mail error", channel: notify.ChannelMail, result: notify.ResultError, want: map[string]string{"channel": "mail", "result": "error"}},
		{name: "mail refused", channel: notify.ChannelMail, result: notify.ResultRefused, want: map[string]string{"channel": "mail", "result": "refused"}},
		{name: "unknown channel", channel: "sms", result: notify.ResultOK, want: map[string]string{"channel": "other", "result": "ok"}},
		{name: "unknown result", channel: notify.ChannelMail, result: "maybe", want: map[string]string{"channel": "mail", "result": "other"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			reg := govue.NewRegistry()
			m := New(reg)
			m.NotificationSent(tc.channel, tc.result)
			if got := count(t, reg, notifications, tc.want); got != 1 {
				t.Errorf("%s%v = %v, want 1", notifications, tc.want, got)
			}
		})
	}
}

// TestSeriesAreFixedByTheDeclaration records values that are not in any set
// and checks that no new series appears beyond "other".
func TestSeriesAreFixedByTheDeclaration(t *testing.T) {
	t.Parallel()

	reg := govue.NewRegistry()
	m := New(reg)
	for _, in := range []string{"a", "b", "https://hooks.example.com/x", "anna@example.org", "AbCdEfGhIjKlMnOpQrStUv"} {
		m.SecretCreated(in)
		m.SecretOpened(in)
		m.NotificationSent(in, in)
	}
	for _, name := range []string{created, opened, notifications} {
		f := family(t, reg, name)
		if f == nil {
			t.Fatalf("%s is not exported", name)
		}
		if got := len(f.GetMetric()); got != 1 {
			t.Errorf("%s has %d series, want 1", name, got)
		}
	}
}

// TestLabelNamesAreAllowed records every declared value, then checks that
// every label name of every burnlink metric is one of the allowed enum names
// and that every metric follows the name scheme.
func TestLabelNamesAreAllowed(t *testing.T) {
	t.Parallel()

	reg := govue.NewRegistry()
	m := New(reg)
	for _, k := range []string{secrets.CreatedNoNotify, secrets.CreatedWebhook, secrets.CreatedMail} {
		m.SecretCreated(k)
	}
	for _, r := range []string{secrets.OpenServed, secrets.OpenUnavailable} {
		m.SecretOpened(r)
	}
	for _, c := range []string{notify.ChannelWebhook, notify.ChannelMail} {
		for _, r := range []string{notify.ResultOK, notify.ResultError, notify.ResultRefused} {
			m.NotificationSent(c, r)
		}
	}

	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather() error = %v", err)
	}
	seen := 0
	for _, f := range families {
		if !strings.HasPrefix(f.GetName(), "burnlink_") {
			continue
		}
		seen++
		if !strings.HasSuffix(f.GetName(), "_total") {
			t.Errorf("%s does not end in _total", f.GetName())
		}
		for _, metric := range f.GetMetric() {
			for _, l := range metric.GetLabel() {
				if !slices.Contains(allowedLabels, l.GetName()) {
					t.Errorf("%s exports label %q, allowed %v", f.GetName(), l.GetName(), allowedLabels)
				}
			}
		}
	}
	if seen != 3 {
		t.Errorf("burnlink metrics = %d, want 3", seen)
	}
}

func TestNewRefusesASecondRegistration(t *testing.T) {
	t.Parallel()

	reg := govue.NewRegistry()
	New(reg)
	defer func() {
		if recover() == nil {
			t.Error("a second New on one registry did not panic")
		}
	}()
	New(reg)
}
