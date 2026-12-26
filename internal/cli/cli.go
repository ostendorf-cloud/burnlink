// SPDX-License-Identifier: Apache-2.0

// Package cli holds the commands of the program burnlink.
//
// No secret, passphrase or link is ever an argument or comes from the environment, and no error
// repeats an argument or a flag value: any of them can be a link that was pasted in the wrong
// place.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// Env is what the commands take from the outside.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// StdinTerminal and StdoutTerminal tell whether a person types or reads there.
	StdinTerminal  bool
	StdoutTerminal bool
	LookupEnv      func(name string) (string, bool)
	// Terminal asks a person, also while standard input is a pipe.
	Terminal Terminal
	// Dir is where a received file goes. Empty means the current directory.
	Dir string
}

// Terminal is the controlling terminal of the program.
type Terminal interface {
	// Available tells whether there is a terminal to ask on.
	Available() bool
	// ReadSecret shows prompt and reads one line without echo.
	ReadSecret(ctx context.Context, prompt string) (string, error)
}

// The exit codes.
const (
	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2
)

// exitError is an error of a command with its exit code. Its text is safe to print.
type exitError struct {
	code int
	text string
}

func (e *exitError) Error() string { return e.text }

func usage(format string, args ...any) error {
	return &exitError{code: exitUsage, text: fmt.Sprintf(format, args...)}
}

func failed(format string, args ...any) error {
	return &exitError{code: exitFailed, text: fmt.Sprintf(format, args...)}
}

const noArgument = "unknown command or unexpected argument. No command takes an argument: " +
	"pass a link to \"burnlink open\" on standard input"

// Run executes the command line args, without the program name, and returns the exit code.
func Run(ctx context.Context, args []string, env Env, version, revision string) int {
	// The hidden commands of shell completion repeat their arguments in errors.
	if len(args) > 0 && (args[0] == cobra.ShellCompRequestCmd || args[0] == cobra.ShellCompNoDescRequestCmd) {
		_, _ = fmt.Fprintln(env.Stderr, "burnlink: "+noArgument)
		return exitUsage
	}
	root := newRoot(env, version, revision) //nolint:contextcheck // The commands take the context of ExecuteContext.
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return exitOK
	}
	var e *exitError
	if !errors.As(err, &e) {
		// An error of cobra itself, which may repeat what was typed.
		e = &exitError{code: exitUsage, text: "wrong use. See \"burnlink --help\""}
	}
	_, _ = fmt.Fprintln(env.Stderr, "burnlink: "+oneLine(e.text))
	return e.code
}

func newRoot(env Env, version, revision string) *cobra.Command {
	full := version + " (" + revision + ")"
	root := &cobra.Command{
		Use:               "burnlink",
		Short:             "Create and open one time secret links",
		Version:           full,
		Args:              noArgs,
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		RunE:              func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	// Not nil, or cobra reads os.Args for an empty command line.
	root.SetArgs([]string{})
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)
	root.SetVersionTemplate("burnlink {{.Version}}\n")
	root.SetFlagErrorFunc(func(cmd *cobra.Command, _ error) error {
		return usage("unknown flag or wrong flag value. See \"%s --help\"", cmd.CommandPath())
	})
	root.SetHelpCommand(&cobra.Command{
		Use:   "help [command]",
		Short: "Help about a command",
		RunE: func(cmd *cobra.Command, args []string) error {
			target, rest, err := cmd.Root().Find(args)
			if err != nil || len(rest) > 0 {
				return usage("%s", noArgument)
			}
			return target.Help()
		},
	})
	root.AddCommand(
		newCreate(env),
		newOpen(env),
		&cobra.Command{
			Use:   "version",
			Short: "Print the version",
			Args:  noArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "burnlink "+full)
				if err != nil {
					return failed("cannot write to standard output")
				}
				return nil
			},
		},
	)
	return root
}

func noArgs(_ *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usage("%s", noArgument)
	}
	return nil
}
