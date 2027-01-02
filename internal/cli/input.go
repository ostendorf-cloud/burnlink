// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/ostendorf-cloud/burnlink/internal/client"
)

// maxLine bounds a link and a passphrase that are read from a pipe or a file.
const maxLine = 64 << 10

const defaultServer = "https://burnlink.de"

// The environment variables. Addresses are no secrets, so they may come from here.
const (
	envServer = "BURNLINK_SERVER"
	envAPIURL = "BURNLINK_API_URL"
)

var errTooLong = errors.New("too long")

// readLimited reads r to its end, at most limit bytes. It gives up when ctx ends, so Ctrl-C
// also ends a program that waits for standard input.
func readLimited(ctx context.Context, r io.Reader, limit int) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
		done <- result{data, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case got := <-done:
		if got.err == nil && len(got.data) > limit {
			return nil, errTooLong
		}
		return got.data, got.err
	}
}

// reason is the cause of a file error without the path, which may be a mistyped link.
func reason(err error) string {
	var pathErr *fs.PathError
	switch {
	case errors.As(err, &pathErr):
		return pathErr.Err.Error()
	case errors.Is(err, errTooLong):
		return "it is too long"
	case errors.Is(err, context.Canceled):
		return "interrupted"
	}
	return "cannot be read"
}

// passphraseFromFile reads a passphrase and drops one trailing line break.
func passphraseFromFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // The person names the file.
	if err != nil {
		return "", failed("cannot read the file of --passphrase-file: %s", reason(err))
	}
	defer func() { _ = f.Close() }()
	data, err := readLimited(ctx, f, maxLine)
	if err != nil {
		return "", failed("cannot read the file of --passphrase-file: %s", reason(err))
	}
	s := string(data)
	if cut, found := strings.CutSuffix(s, "\n"); found {
		s = strings.TrimSuffix(cut, "\r")
	}
	if s == "" {
		return "", usage("the passphrase in the file of --passphrase-file is empty")
	}
	if !utf8.ValidString(s) {
		return "", failed("the passphrase in the file of --passphrase-file is not valid UTF-8")
	}
	return s, nil
}

// address returns the flag, else the environment variable, else fallback.
func address(env Env, flag string, set bool, name, fallback string) string {
	if set {
		return flag
	}
	if v, ok := env.LookupEnv(name); ok && v != "" {
		return v
	}
	return fallback
}

// apiOrigin is the origin somebody named for the API: --api-url, else BURNLINK_API_URL, else nil.
func apiOrigin(env Env, flag string, set bool) (*url.URL, error) {
	v := address(env, flag, set, envAPIURL, "")
	if v == "" && !set {
		return nil, nil
	}
	u, err := client.ParseOrigin(v)
	if err != nil {
		return nil, usage("--api-url or %s is %s, without a path", envAPIURL, client.ErrAddress)
	}
	return u, nil
}

// findAPI returns the API at the named origin, else the one the settings of the page name.
// unchanged says in the error that nothing happened to the secret.
func findAPI(ctx context.Context, page, named *url.URL, unchanged string) (client.API, error) {
	if named != nil {
		return client.APIAt(page, named), nil
	}
	api, err := client.DiscoverAPI(ctx, page)
	if err != nil {
		return client.API{}, failed("cannot ask the page at %s for its API: %s. %s. --api-url names the API without the page",
			page.Host, err, unchanged)
	}
	return api, nil
}
