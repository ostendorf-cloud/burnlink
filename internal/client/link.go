// SPDX-License-Identifier: Apache-2.0

// Package client is the Go side of what the web app does with a server: it reads and builds the
// link of a secret and calls the API. No error of this package holds an id, a key or a link.
package client

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"github.com/ostendorf-cloud/burnlink/internal/payload"
)

// The sizes of the two parts of a fragment, in bytes. A secret id is SecretId of
// api/openapi.yaml, the key is keyBytes of the payload format.
const (
	idBytes  = 16
	keyBytes = 32
)

// Why a link or an address is refused. The texts are fixed: what was refused is never repeated.
var (
	ErrLink    = errors.New("this is not a burnlink link. Use the link exactly as it was shared, including everything after the #")
	ErrAddress = errors.New("not an address like https://burnlink.example. Only https is used, and http for localhost")
)

// The path of the page behind a link: /<locale>/s or /<locale>/s/, with an optional path before it.
var secretPath = regexp.MustCompile(`/[a-z]{2}-[A-Z]{2}/s/?$`)

// Link is the parsed link of a secret.
type Link struct {
	// Origin is the scheme and the host of the link. The API is served there.
	Origin *url.URL
	ID     string
	Key    []byte
}

// ParseLink reads <base>/<locale>/s#<id>.<key> as it is shared, and <base>/<locale>/s/#<id>.<key>
// as the address bar holds it after the server has redirected to the page. The fragment follows the
// rules of the web app (apps/app/app/utils/secret-link.ts).
func ParseLink(s string) (Link, error) {
	base, fragment, found := strings.Cut(strings.TrimSpace(s), "#")
	if !found {
		return Link{}, ErrLink
	}
	u, err := parseAddress(base)
	if err != nil || !secretPath.MatchString(u.Path) {
		return Link{}, ErrLink
	}
	id, encodedKey, found := strings.Cut(fragment, ".")
	if !found || !validID(id) {
		return Link{}, ErrLink
	}
	key, err := payload.DecodeBase64URL(encodedKey)
	if err != nil || len(key) != keyBytes {
		return Link{}, ErrLink
	}
	return Link{Origin: &url.URL{Scheme: u.Scheme, Host: u.Host}, ID: id, Key: key}, nil
}

// BuildLink returns the link a sender shares. server is the address of the web app.
func BuildLink(server *url.URL, locale, id string, key []byte) string {
	return strings.TrimRight(server.String(), "/") + "/" + locale + "/s#" + id + "." + payload.EncodeBase64URL(key)
}

// ParseServer reads the address of a web app, which may be served below a path.
func ParseServer(s string) (*url.URL, error) {
	if strings.Contains(s, "#") {
		return nil, ErrAddress
	}
	return parseAddress(strings.TrimRight(strings.TrimSpace(s), "/"))
}

// ParseOrigin reads the address of an API, which is at the root of its host.
func ParseOrigin(s string) (*url.URL, error) {
	u, err := ParseServer(s)
	if err != nil || u.Path != "" {
		return nil, ErrAddress
	}
	return u, nil
}

func parseAddress(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	// The error of url.Parse repeats its input, so it is dropped.
	if err != nil || u.Host == "" || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery {
		return nil, ErrAddress
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && loopback(u.Hostname()):
	default:
		return nil, ErrAddress
	}
	return u, nil
}

func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

func validID(id string) bool {
	b, err := payload.DecodeBase64URL(id)
	return err == nil && len(b) == idBytes
}
