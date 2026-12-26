// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ostendorf-cloud/burnlink/internal/payload"
)

// deliver writes the content of an opened secret. output is the file of --output, or nil.
func deliver(env Env, content payload.Content, output *os.File) error {
	data := content.Data
	if content.Kind == payload.KindText {
		data = []byte(content.Text)
	}
	switch {
	case output != nil:
		if err := writeClose(output, data); err != nil {
			return rescue(data, "cannot write the file of --output: "+reason(err))
		}
		return nil
	case content.Kind == payload.KindText:
		return printText(env, content.Text)
	}
	return saveFile(env, content.Name, data)
}

func writeClose(f *os.File, data []byte) error {
	_, err := f.Write(data)
	return errors.Join(err, f.Close())
}

// printText writes the text byte for byte. On a terminal, what could steer it is shown instead,
// because the sender wrote the text.
func printText(env Env, text string) error {
	out, changed := text, false
	if env.StdoutTerminal {
		out, changed = visible(text)
	}
	if _, err := fmt.Fprint(env.Stdout, out); err != nil {
		return rescue([]byte(text), "cannot write to standard output")
	}
	if env.StdoutTerminal && !strings.HasSuffix(out, "\n") {
		_, _ = fmt.Fprintln(env.Stderr)
	}
	if changed {
		_, _ = fmt.Fprintln(env.Stderr, "Control characters of the text are shown as \\uXXXX. A pipe or --output gets the text unchanged.")
	}
	return nil
}

func isBidiControl(r rune) bool {
	return r == 0x061c || r == 0x200e || r == 0x200f || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// visible replaces control characters, other than line break and tab, and bidirectional
// controls by their escape.
func visible(text string) (string, bool) {
	var b strings.Builder
	changed := false
	for _, r := range text {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || isBidiControl(r)) {
			fmt.Fprintf(&b, "\\u%04x", r)
			changed = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String(), changed
}

// oneLine is visible for a message of one line: a line break is shown too.
func oneLine(message string) string {
	shown, _ := visible(message)
	return strings.ReplaceAll(shown, "\n", `\u000a`)
}

// The longest name of a received file, in characters as on the page and in bytes, which leaves
// room below the usual limit of 255 for a number.
const (
	maxNameRunes = 120
	maxNameBytes = 200
)

// cleanName makes the name of the sender a plain file name. The rules are those of
// apps/app/app/utils/safe-name.ts, and stricter: a file on disk is more than a download label.
func cleanName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case isBidiControl(r):
		case unicode.IsControl(r), strings.ContainsRune(`/\<>:"|?*`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimLeft(strings.TrimSpace(b.String()), ". ")
	n, end := 0, len(cleaned)
	for i, r := range cleaned {
		if n == maxNameRunes || i+utf8.RuneLen(r) > maxNameBytes {
			end = i
			break
		}
		n++
	}
	cleaned = cleaned[:end]
	if cleaned == "" || !filepath.IsLocal(cleaned) {
		return "secret"
	}
	return cleaned
}

// createNew creates a file of mode 0600 named name in dir, or name-1, name-2 and so on.
func createNew(dir, name string) (*os.File, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	candidate := name
	for i := 1; ; i++ {
		f, err := os.OpenFile(filepath.Join(dir, candidate), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // cleanName made the name local.
		if !errors.Is(err, fs.ErrExist) || i > 10_000 {
			return f, err
		}
		candidate = stem + "-" + strconv.Itoa(i) + ext
	}
}

func saveFile(env Env, sent string, data []byte) error {
	dir := env.Dir
	if dir == "" {
		dir = "."
	}
	f, err := createNew(dir, cleanName(sent))
	if err == nil {
		if err = writeClose(f, data); err == nil {
			_, _ = fmt.Fprintln(env.Stderr, "Saved "+f.Name())
			return nil
		}
		_ = os.Remove(f.Name())
	}
	path, err := writeTemp(data)
	if err != nil {
		return failed("cannot save the file: %s. %s", reason(err), lost)
	}
	_, _ = fmt.Fprintln(env.Stderr, "Cannot write to the current directory. Saved "+path)
	return nil
}

func writeTemp(data []byte) (string, error) {
	f, err := os.CreateTemp("", "burnlink-*")
	if err != nil {
		return "", err
	}
	if err := writeClose(f, data); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// rescue keeps a secret that could not go where it was meant to: the server has deleted it.
func rescue(data []byte, problem string) error {
	path, err := writeTemp(data)
	if err != nil {
		return failed("%s. %s", problem, lost)
	}
	return failed("%s. The secret is saved in %s", problem, path)
}
