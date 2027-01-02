// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/ostendorf-cloud/burnlink/internal/client"
	"github.com/ostendorf-cloud/burnlink/internal/payload"
)

type openOptions struct {
	passphraseFile string
	noPassphrase   bool
	output         string
	apiURL         string
}

func newOpen(env Env) *cobra.Command {
	var o openOptions
	cmd := &cobra.Command{
		Use:   "open",
		Short: "Open a link and print or save the secret",
		Long: "Open a link and print or save the secret. The server deletes it in the same step.\n\n" +
			"The link comes from standard input. On a terminal it is asked for, without echo.",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return open(cmd.Context(), env, o, cmd.Flags().Changed)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.passphraseFile, "passphrase-file", "", "read the passphrase from this file")
	f.BoolVar(&o.noPassphrase, "no-passphrase", false, "for a script: the secret has no passphrase. One that has one is lost")
	f.StringVar(&o.output, "output", "", "write the content to this new file")
	f.StringVar(&o.apiURL, "api-url", "", "address of the API (default $"+envAPIURL+", else the one the page of the link names)")
	return cmd
}

// lost ends every message about a secret that was opened and cannot be shown.
const lost = "The server has already deleted the secret, so it is lost"

// open does everything that can fail without the server before it takes the secret.
func open(ctx context.Context, env Env, o openOptions, set func(string) bool) (err error) {
	fromFile := set("passphrase-file")
	if fromFile && o.noPassphrase {
		return usage("use --passphrase-file or --no-passphrase, not both")
	}
	link, err := readLink(ctx, env)
	if err != nil {
		return err
	}
	named, err := apiOrigin(env, o.apiURL, set("api-url"))
	if err != nil {
		return err
	}
	passphrase := ""
	if fromFile {
		if passphrase, err = passphraseFromFile(ctx, o.passphraseFile); err != nil {
			return err
		}
	}
	if !fromFile && !o.noPassphrase && !env.Terminal.Available() {
		return usage("there is no terminal to ask for a passphrase. " +
			"Use --passphrase-file or --no-passphrase. The secret was not opened")
	}
	codec, err := payload.New()
	if err != nil {
		return failed("%s", err)
	}

	var output *os.File
	if set("output") {
		output, err = os.OpenFile(o.output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return failed("cannot create the file of --output: %s. The secret was not opened", reason(err))
		}
		defer func() {
			_ = output.Close()
			if err != nil {
				removeEmpty(o.output)
			}
		}()
	}

	api, err := findAPI(ctx, link.Origin, named, notOpened)
	if err != nil {
		return err
	}
	ciphertext, err := client.New(api).Open(ctx, link.ID)
	if err != nil {
		return openError(api, err)
	}
	content, err := decrypt(ctx, env, codec, ciphertext, link.Key, passphrase, o.noPassphrase)
	if err != nil {
		return err
	}
	return deliver(env, content, output)
}

func removeEmpty(path string) {
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() == 0 {
		_ = os.Remove(path)
	}
}

func readLink(ctx context.Context, env Env) (client.Link, error) {
	var (
		s   string
		err error
	)
	if env.StdinTerminal {
		s, err = env.Terminal.ReadSecret(ctx, "Link: ")
	} else {
		var data []byte
		data, err = readLimited(ctx, env.Stdin, maxLine)
		s = string(data)
	}
	if err != nil {
		return client.Link{}, failed("no link was read")
	}
	link, err := client.ParseLink(s)
	if err != nil {
		return client.Link{}, failed("%s", err)
	}
	return link, nil
}

// decrypt opens the payload. The server no longer has it, so a wrong passphrase is asked for
// again, without a limit, as long as there is a terminal.
func decrypt(ctx context.Context, env Env, codec *payload.Codec, ciphertext, key []byte, fromFile string, noPassphrase bool) (payload.Content, error) {
	needed, err := codec.NeedsPassphrase(ciphertext)
	if err != nil {
		return payload.Content{}, decryptError(err)
	}
	if !needed {
		content, err := codec.Decrypt(ciphertext, key, "")
		if err != nil {
			return payload.Content{}, decryptError(err)
		}
		return content, nil
	}
	if noPassphrase {
		return payload.Content{}, failed("the secret has a passphrase, but --no-passphrase was given. %s", lost)
	}
	if fromFile != "" {
		content, err := codec.Decrypt(ciphertext, key, fromFile)
		switch {
		case err == nil:
			return content, nil
		case !errors.Is(err, payload.ErrFailed):
			return payload.Content{}, decryptError(err)
		case !env.Terminal.Available():
			return payload.Content{}, failed("the passphrase of --passphrase-file or the link is wrong. %s", lost)
		}
		_, _ = fmt.Fprintln(env.Stderr, "The passphrase of --passphrase-file or the link is wrong.")
	}
	const prompt = "The server has already deleted the secret. Ending the program loses it.\nPassphrase: "
	for {
		passphrase, err := env.Terminal.ReadSecret(ctx, prompt)
		switch {
		case errors.Is(err, errLineTooLong):
			_, _ = fmt.Fprintln(env.Stderr, "The line is too long.")
			continue
		case err != nil:
			return payload.Content{}, failed("no passphrase was read. %s", lost)
		case passphrase == "" || !utf8.ValidString(passphrase):
			_, _ = fmt.Fprintln(env.Stderr, "Enter the passphrase.")
			continue
		}
		content, err := codec.Decrypt(ciphertext, key, passphrase)
		switch {
		case err == nil:
			return content, nil
		case !errors.Is(err, payload.ErrFailed):
			return payload.Content{}, decryptError(err)
		}
		_, _ = fmt.Fprintln(env.Stderr, "The passphrase or the link is wrong.")
	}
}

func decryptError(err error) error {
	if errors.Is(err, payload.ErrUnsupported) {
		return failed("the secret uses a format this version does not know. %s", lost)
	}
	return failed("the link is incomplete or damaged. %s", lost)
}

const notOpened = "The secret was not opened"

func openError(api client.API, err error) error {
	const perhaps = "The secret may have been opened. Try again: if it is not available then, it is gone"
	switch {
	case errors.Is(err, client.ErrNotAvailable):
		return failed("API at %s: %s: it is unknown, expired or was already opened", api.Host(), err)
	case errors.Is(err, client.ErrRateLimited), errors.Is(err, client.ErrNoConnection):
		return failed("API at %s: %s. %s", api.Host(), err, notOpened)
	}
	return failed("API at %s: %s. %s", api.Host(), err, perhaps)
}
