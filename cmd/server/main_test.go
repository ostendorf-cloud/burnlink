// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestRunRefusesAnythingButTheCommands(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{nil, {"serve", "extra"}, {"migrate"}, {"--help"}, {""}} {
		if got := run(args); got != 2 {
			t.Errorf("run(%v) = %d, want 2", args, got)
		}
	}
}

func TestVersionNeedsNoConfiguration(t *testing.T) {
	t.Parallel()

	for _, arg := range []string{"version", "--version"} {
		if got := run([]string{arg}); got != 0 {
			t.Errorf("run(%q) = %d, want 0", arg, got)
		}
	}
	if got, want := versionLine(), "burnlink dev (unknown)"; got != want {
		t.Errorf("versionLine = %q, want %q", got, want)
	}
}
