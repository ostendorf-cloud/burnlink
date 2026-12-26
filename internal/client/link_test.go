// SPDX-License-Identifier: Apache-2.0

package client_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/burnlink/internal/client"
	"github.com/ostendorf-cloud/burnlink/internal/payload"
)

const id = "AAAAAAAAAAAAAAAAAAAAAA"

func sequence(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

var encodedKey = payload.EncodeBase64URL(sequence(32))

func TestParseLink(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ link, origin string }{
		"plain":        {"https://burnlink.de/en-US/s#" + id + "." + encodedKey, "https://burnlink.de"},
		"German":       {"https://burnlink.de/de-DE/s#" + id + "." + encodedKey, "https://burnlink.de"},
		"below a path": {"https://example.com/app/en-US/s#" + id + "." + encodedKey, "https://example.com"},
		"white space":  {"  https://burnlink.de/en-US/s#" + id + "." + encodedKey + "\r\n", "https://burnlink.de"},
		"localhost":    {"http://localhost:3000/en-US/s#" + id + "." + encodedKey, "http://localhost:3000"},
		"loopback":     {"http://127.0.0.1:8080/en-US/s#" + id + "." + encodedKey, "http://127.0.0.1:8080"},
		"loopback v6":  {"http://[::1]:8080/en-US/s#" + id + "." + encodedKey, "http://[::1]:8080"},
		// The address bar of a served page holds this form, after the redirect of /<locale>/s.
		"slash":              {"https://burnlink.de/en-US/s/#" + id + "." + encodedKey, "https://burnlink.de"},
		"slash below a path": {"https://example.com/app/de-DE/s/#" + id + "." + encodedKey, "https://example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			link, err := client.ParseLink(tc.link)
			if err != nil {
				t.Fatalf("ParseLink: %v", err)
			}
			got := []string{link.Origin.String(), link.ID, payload.EncodeBase64URL(link.Key)}
			if diff := cmp.Diff([]string{tc.origin, id, encodedKey}, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestParseLinkRefuses(t *testing.T) {
	t.Parallel()
	page := "https://burnlink.de/en-US/s#"
	links := map[string]string{
		"no fragment":       "https://burnlink.de/en-US/s",
		"no scheme":         "burnlink.de/en-US/s#" + id + "." + encodedKey,
		"http elsewhere":    "http://burnlink.de/en-US/s#" + id + "." + encodedKey,
		"http private":      "http://10.0.0.1/en-US/s#" + id + "." + encodedKey,
		"other path":        "https://burnlink.de/en-US/#" + id + "." + encodedKey,
		"two slashes":       "https://burnlink.de/en-US/s//#" + id + "." + encodedKey,
		"no locale":         "https://burnlink.de/s#" + id + "." + encodedKey,
		"user":              "https://a@burnlink.de/en-US/s#" + id + "." + encodedKey,
		"query":             "https://burnlink.de/en-US/s?x=1#" + id + "." + encodedKey,
		"bad escape":        "https://burnlink.de/%zz/s#" + id + "." + encodedKey,
		"empty":             page,
		"no dot":            page + id,
		"only a key":        page + encodedKey,
		"two dots":          page + id + "." + encodedKey + ".x",
		"empty id":          page + "." + encodedKey,
		"empty key":         page + id + ".",
		"id too short":      page + id[:len(id)-4] + "." + encodedKey,
		"id too long":       page + id + "AAAA." + encodedKey,
		"id not canonical":  page + id[:len(id)-1] + "B." + encodedKey,
		"id standard":       page + "AAAAAAAAAAAAAAAAAAA+/A." + encodedKey,
		"key not base64url": page + id + ".a b",
		"key standard":      page + id + ".ab+/",
		"key padded":        page + id + "." + encodedKey + "=",
		"key too short":     page + id + "." + payload.EncodeBase64URL(sequence(31)),
		"key too long":      page + id + "." + payload.EncodeBase64URL(make([]byte, 33)),
		"key not canonical": page + id + "." + encodedKey[:len(encodedKey)-1] + "B",
	}
	for name, link := range links {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := client.ParseLink(link); !errors.Is(err, client.ErrLink) {
				t.Errorf("ParseLink = %v, want ErrLink", err)
			}
		})
	}
}

func TestAddresses(t *testing.T) {
	t.Parallel()
	server, err := client.ParseServer("https://example.com/app/")
	if err != nil {
		t.Fatalf("ParseServer: %v", err)
	}
	want := "https://example.com/app/de-DE/s#" + id + "." + encodedKey
	if got := client.BuildLink(server, "de-DE", id, sequence(32)); got != want {
		t.Errorf("BuildLink = %q, want %q", got, want)
	}
	for _, bad := range []string{"", "http://example.com", "ftp://localhost", "https://example.com/#x", "https://u:p@example.com", "https://"} {
		if _, err := client.ParseServer(bad); !errors.Is(err, client.ErrAddress) {
			t.Errorf("ParseServer(%q) = %v, want ErrAddress", bad, err)
		}
	}
	if _, err := client.ParseOrigin("https://api.example.com/"); err != nil {
		t.Errorf("ParseOrigin with a slash: %v", err)
	}
	if _, err := client.ParseOrigin("https://example.com/api"); !errors.Is(err, client.ErrAddress) {
		t.Errorf("ParseOrigin with a path = %v, want ErrAddress", err)
	}
}
