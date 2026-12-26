// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"golang.org/x/term"
)

var errLineTooLong = errors.New("the line is too long")

// System returns the environment of the running process.
func System() Env {
	return Env{
		Stdin:          os.Stdin,
		Stdout:         os.Stdout,
		Stderr:         os.Stderr,
		StdinTerminal:  term.IsTerminal(fd(os.Stdin)),
		StdoutTerminal: term.IsTerminal(fd(os.Stdout)),
		LookupEnv:      os.LookupEnv,
		Terminal:       systemTerminal{},
	}
}

func fd(f *os.File) int {
	return int(f.Fd()) //nolint:gosec // A file descriptor fits an int.
}

// systemTerminal is the controlling terminal: /dev/tty, or the console on Windows.
type systemTerminal struct{}

func (systemTerminal) open() (in, out *os.File, err error) {
	inName, outName := "/dev/tty", "/dev/tty"
	if runtime.GOOS == "windows" {
		inName, outName = "CONIN$", "CONOUT$"
	}
	if in, err = os.OpenFile(inName, os.O_RDWR, 0); err != nil {
		return nil, nil, fmt.Errorf("open the terminal: %w", err)
	}
	if out, err = os.OpenFile(outName, os.O_RDWR, 0); err != nil {
		_ = in.Close()
		return nil, nil, fmt.Errorf("open the terminal: %w", err)
	}
	return in, out, nil
}

// Available tells whether the program has a terminal.
func (t systemTerminal) Available() bool {
	in, out, err := t.open()
	if err != nil {
		return false
	}
	defer func() { _, _ = in.Close(), out.Close() }()
	return term.IsTerminal(fd(in))
}

// maxTyped is what the line editor of the system hands over. A longer line is cut off
// without a word, so a line of this length is refused.
func maxTyped() int {
	switch runtime.GOOS {
	case "darwin":
		return 1023
	case "linux":
		return 4095
	}
	return 1 << 16
}

// ReadSecret reads a line without echo. When ctx ends, for example by Ctrl-C, it restores the
// terminal and returns.
func (t systemTerminal) ReadSecret(ctx context.Context, prompt string) (string, error) {
	in, out, err := t.open()
	if err != nil {
		return "", err
	}
	inFd := fd(in)
	state, err := term.GetState(inFd)
	if err != nil {
		_, _ = in.Close(), out.Close()
		return "", fmt.Errorf("read the terminal: %w", err)
	}
	if ctx.Err() != nil {
		_, _ = in.Close(), out.Close()
		return "", ctx.Err()
	}
	_, _ = fmt.Fprint(out, prompt)

	type result struct {
		line []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		line, err := term.ReadPassword(inFd)
		done <- result{line, err}
	}()
	select {
	case <-ctx.Done():
		// The read goes on until the program ends, so the files stay open.
		_ = term.Restore(inFd, state)
		_, _ = fmt.Fprintln(out)
		return "", ctx.Err()
	case got := <-done:
		_, _ = fmt.Fprintln(out)
		_, _ = in.Close(), out.Close()
		switch {
		case got.err != nil:
			return "", fmt.Errorf("read the terminal: %w", got.err)
		case len(got.line) >= maxTyped():
			return "", errLineTooLong
		}
		return string(got.line), nil
	}
}
