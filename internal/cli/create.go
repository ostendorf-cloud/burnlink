// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/ostendorf-cloud/burnlink/internal/client"
	"github.com/ostendorf-cloud/burnlink/internal/config"
	"github.com/ostendorf-cloud/burnlink/internal/payload"
)

type createOptions struct {
	file           string
	passphrase     bool
	passphraseFile string
	lifetime       string
	locale         string
	server         string
	apiURL         string
}

func newCreate(env Env) *cobra.Command {
	var o createOptions
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Store a secret and print its link",
		Long: "Store a secret and print its link.\n\n" +
			"The text comes from standard input, byte for byte. On a terminal it is asked for,\n" +
			"as one line without echo.",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return create(cmd.Context(), env, o, cmd.Flags().Changed)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.file, "file", "", "send this file instead of a text")
	f.BoolVar(&o.passphrase, "passphrase", false, "ask for a passphrase")
	f.StringVar(&o.passphraseFile, "passphrase-file", "", "read the passphrase from this file")
	f.StringVar(&o.lifetime, "lifetime", "", "how long the link works, for example 30m, 24h or 7d")
	f.StringVar(&o.locale, "locale", "en-US", "language of the page behind the link: en-US or de-DE")
	f.StringVar(&o.server, "server", "", "address of the web app (default $"+envServer+", else "+defaultServer+")")
	f.StringVar(&o.apiURL, "api-url", "", "address of the API (default $"+envAPIURL+", else the one the web app names)")
	return cmd
}

func create(ctx context.Context, env Env, o createOptions, set func(string) bool) error {
	if o.passphrase && set("passphrase-file") {
		return usage("use --passphrase or --passphrase-file, not both")
	}
	if o.passphrase && !env.Terminal.Available() {
		return usage("--passphrase needs a terminal. A script uses --passphrase-file")
	}
	if o.locale != "en-US" && o.locale != "de-DE" {
		return usage("--locale is en-US or de-DE")
	}
	var lifetime *int64
	if set("lifetime") {
		d, err := config.ParseDuration(o.lifetime)
		if err != nil || d < time.Second || d%time.Second != 0 {
			return usage("--lifetime is a duration in whole seconds like 30m, 24h or 7d")
		}
		seconds := int64(d / time.Second)
		lifetime = &seconds
	}
	server, err := client.ParseServer(address(env, o.server, set("server"), envServer, defaultServer))
	if err != nil {
		return usage("--server or %s is %s", envServer, client.ErrAddress)
	}
	named, err := apiOrigin(env, o.apiURL, set("api-url"))
	if err != nil {
		return err
	}
	passphrase := ""
	if set("passphrase-file") {
		if passphrase, err = passphraseFromFile(ctx, o.passphraseFile); err != nil {
			return err
		}
	}

	api, err := findAPI(ctx, server, named, noLink)
	if err != nil {
		return err
	}
	c := client.New(api)
	limits, err := c.Config(ctx)
	if err != nil {
		return createError(api, err)
	}
	if l := limits.Lifetime; lifetime != nil && (*lifetime < l.MinSeconds || *lifetime > l.MaxSeconds) {
		return usage("--lifetime is outside the limits of the server: %s to %s",
			time.Duration(l.MinSeconds)*time.Second, time.Duration(l.MaxSeconds)*time.Second)
	}
	maxBytes := min(limits.MaxCiphertextBytes, client.MaxCiphertextBytes)

	content, err := readContent(ctx, env, o.file, set("file"), maxBytes)
	if err != nil {
		return err
	}
	if o.passphrase {
		if passphrase, err = newPassphrase(ctx, env.Terminal); err != nil {
			return err
		}
	}

	codec, err := payload.New()
	if err != nil {
		return failed("%s", err)
	}
	key, err := codec.GenerateKey()
	if err != nil {
		return failed("%s", err)
	}
	ciphertext, err := codec.Encrypt(content, key, passphrase)
	if err != nil {
		return failed("cannot encrypt: %s", err)
	}
	if len(ciphertext) > maxBytes {
		return tooLarge(maxBytes)
	}
	stored, err := c.Create(ctx, ciphertext, lifetime)
	if err != nil {
		return createError(api, err)
	}

	if _, err := fmt.Fprintln(env.Stdout, client.BuildLink(server, o.locale, stored.Id, key)); err != nil {
		return failed("cannot write the link to standard output")
	}
	_, _ = fmt.Fprintf(env.Stderr, "The link works once, until %s.\n", stored.ExpiresAt.Local().Format("2006-01-02 15:04 MST"))
	if passphrase != "" {
		_, _ = fmt.Fprintln(env.Stderr, "Send the passphrase by another channel than the link.")
	}
	return nil
}

func tooLarge(maxBytes int) error {
	return failed("the secret is too large. The limit is %d bytes after encryption", maxBytes)
}

// readContent reads the file or the text. The encrypted payload is larger than its content, so
// an input over maxBytes cannot fit and is not read further.
func readContent(ctx context.Context, env Env, path string, isFile bool, maxBytes int) (payload.Content, error) {
	var (
		data []byte
		err  error
	)
	switch {
	case isFile:
		f, openErr := os.Open(path) //nolint:gosec // The person names the file.
		if openErr != nil {
			return payload.Content{}, failed("cannot read the file of --file: %s", reason(openErr))
		}
		defer func() { _ = f.Close() }()
		data, err = readLimited(ctx, f, maxBytes)
	case env.StdinTerminal:
		var line string
		line, err = env.Terminal.ReadSecret(ctx, "Secret (one line): ")
		data = []byte(line)
	default:
		data, err = readLimited(ctx, env.Stdin, maxBytes)
	}
	switch {
	case errors.Is(err, errTooLong):
		return payload.Content{}, tooLarge(maxBytes)
	case errors.Is(err, errLineTooLong):
		return payload.Content{}, failed("the line is too long to type. Send it through standard input or --file")
	case err != nil && isFile:
		return payload.Content{}, failed("cannot read the file of --file: %s", reason(err))
	case err != nil:
		return payload.Content{}, failed("no secret was read")
	case len(data) == 0:
		return payload.Content{}, failed("the secret is empty")
	}
	if isFile {
		name := filepath.Base(path)
		if !utf8.ValidString(name) {
			return payload.Content{}, failed("the name of the file is not valid UTF-8")
		}
		return payload.Content{Kind: payload.KindFile, Name: name, Mime: "application/octet-stream", Data: data}, nil
	}
	if !utf8.Valid(data) {
		return payload.Content{}, failed("the text is not valid UTF-8. Send it as a file with --file")
	}
	return payload.Content{Kind: payload.KindText, Text: string(data)}, nil
}

func newPassphrase(ctx context.Context, terminal Terminal) (string, error) {
	first, err := terminal.ReadSecret(ctx, "Passphrase: ")
	if err != nil {
		return "", failed("no passphrase was read")
	}
	if first == "" {
		return "", usage("the passphrase is empty")
	}
	if !utf8.ValidString(first) {
		return "", failed("the passphrase is not valid UTF-8")
	}
	second, err := terminal.ReadSecret(ctx, "Passphrase again: ")
	if err != nil {
		return "", failed("no passphrase was read")
	}
	if first != second {
		return "", failed("the two passphrases differ. Nothing was stored")
	}
	return first, nil
}

const noLink = "No link was made"

func createError(api client.API, err error) error {
	switch {
	case errors.Is(err, client.ErrConnectionLost):
		return failed("API at %s: %s. The secret may have been stored, but there is no link to it", api.Host(), err)
	case errors.Is(err, client.ErrNotBurnlink):
		return failed("API at %s: %s. Check --server and --api-url", api.Host(), err)
	}
	return failed("API at %s: %s. %s", api.Host(), err, noLink)
}
