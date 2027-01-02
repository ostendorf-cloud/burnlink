// SPDX-License-Identifier: Apache-2.0

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	// settingsPath is the public file the web app reads its settings from.
	settingsPath = "/config.json"
	// maxSettings caps that file. It holds addresses and the text about an operator.
	maxSettings = 64 << 10
)

// ErrSettings means the settings of the page do not tell where the API is.
var ErrSettings = errors.New("the settings of the page in " + settingsPath + " cannot be used")

// API is the place where an installation answers the API.
type API struct {
	base string
	host string
}

// Host is the host of the API, for a message.
func (a API) Host() string { return a.host }

// APIAt returns the API at origin for the page at page. On the host of the page the API is below
// /api, on a host of its own it is at the root.
func APIAt(page, origin *url.URL) API {
	path := "/v1"
	if sameOrigin(page, origin) {
		path = "/api/v1"
	}
	return API{base: root(origin) + path, host: origin.Host}
}

// DiscoverAPI asks the page where its API is. The request holds nothing but the host of page. An
// answer that cannot be read is an error and never a guess: a wrong guess would send the id of a
// secret to the wrong server.
func DiscoverAPI(ctx context.Context, page *url.URL) (API, error) {
	// The connection is not kept. A call that takes a secret would otherwise start on one the
	// server may have closed by then, and could not tell that from a lost answer.
	status, answer, err := send(ctx, request{
		method: http.MethodGet, address: root(page) + settingsPath, limit: maxSettings, closes: true,
	})
	switch {
	case isRedirect(status):
		return API{}, fmt.Errorf("%w: the answer is a redirect, which is not followed", ErrSettings)
	case status != 0 && status != http.StatusOK:
		return API{}, fmt.Errorf("%w: HTTP status %d", ErrSettings, status)
	case err != nil:
		return API{}, err
	case len(answer) > maxSettings:
		return API{}, fmt.Errorf("%w: the file is too large", ErrSettings)
	}

	// A map, because the field of a struct would also match a name in another case.
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(answer, &settings); err != nil || settings == nil {
		return API{}, fmt.Errorf("%w: the file is not a JSON object", ErrSettings)
	}
	var address *string
	if raw, ok := settings["api_url"]; ok {
		if err := json.Unmarshal(raw, &address); err != nil || address == nil {
			return API{}, fmt.Errorf("%w: api_url is not a text", ErrSettings)
		}
	}
	if address == nil || *address == "" {
		return APIAt(page, page), nil
	}
	origin, err := ParseOrigin(*address)
	if err != nil {
		return API{}, fmt.Errorf("%w: api_url is %w", ErrSettings, err)
	}
	return APIAt(page, origin), nil
}

func root(u *url.URL) string { return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String() }

func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}

func port(u *url.URL) string {
	switch {
	case u.Port() != "":
		return u.Port()
	case u.Scheme == "http":
		return "80"
	}
	return "443"
}
