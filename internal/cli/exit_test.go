package cli

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// The exit codes are public contract (cli-contract spec, "Exit codes").
func TestExitCodesMatchContract(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  int
		want int
	}{
		{"ExitOK", ExitOK, 0},
		{"ExitError", ExitError, 1},
		{"ExitUsage", ExitUsage, 2},
		{"ExitNotFound", ExitNotFound, 3},
		{"ExitAmbiguous", ExitAmbiguous, 4},
		{"ExitBlocked", ExitBlocked, 5},
		{"ExitConflict", ExitConflict, 6},
		{"ExitHookFailed", ExitHookFailed, 7},
		{"ExitHookNotApproved", ExitHookNotApproved, 8},
		{"ExitInterrupted", ExitInterrupted, 130},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestErrorCarriesCodeMessageAndHints(t *testing.T) {
	var err error = &Error{Code: ExitNotFound, Msg: "not a git repository: /x", Hints: []string{"run it inside a repository"}}

	if err.Error() != "not a git repository: /x" {
		t.Errorf("Error() = %q", err.Error())
	}
	var e *Error
	if !errors.As(fmt.Errorf("wrapped: %w", err), &e) || e.Code != ExitNotFound || len(e.Hints) != 1 {
		t.Errorf("errors.As through a wrap = %+v", e)
	}
}

// A reported error prints nothing with --json: the command's document on
// stdout already says what failed. Without --json it prints as always.
func TestPrintReportedError(t *testing.T) {
	var stderr strings.Builder
	a := &app{env: Env{Stderr: &stderr}}
	e := &Error{Code: ExitError, Msg: "1 error found", Reported: true}
	a.printError(e, true)
	if stderr.Len() != 0 {
		t.Errorf("with --json, stderr = %q", stderr.String())
	}
	a.printError(e, false)
	if stderr.String() != "wt: 1 error found\n" {
		t.Errorf("without --json, stderr = %q", stderr.String())
	}
}
