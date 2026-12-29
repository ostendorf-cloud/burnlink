// SPDX-License-Identifier: Apache-2.0

package problem_test

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/problem"
)

// allCodes are the error codes of the contract. A new code in the contract fails Valid here until
// the table has a status for it.
func allCodes() []gen.ErrorCode {
	var out []gen.ErrorCode
	for _, code := range []gen.ErrorCode{
		gen.NotFound, gen.ValidationFailed, gen.OriginNotAllowed, gen.UnsupportedMediaType,
		gen.PayloadTooLarge, gen.RateLimited, gen.Internal,
	} {
		if code.Valid() {
			out = append(out, code)
		}
	}
	return out
}

func TestEveryCodeOfTheContractHasAStatus(t *testing.T) {
	t.Parallel()

	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatalf("GetSpec: %v", err)
	}
	enum := spec.Components.Schemas["ErrorCode"].Value.Enum
	if len(enum) != len(problem.StatusByCode) || len(enum) != len(allCodes()) {
		t.Errorf("the contract has %d codes, the table %d, the test %d", len(enum), len(problem.StatusByCode), len(allCodes()))
	}
	for _, v := range enum {
		code, _ := v.(string)
		if status := problem.StatusByCode[gen.ErrorCode(code)]; status < 400 || status > 599 {
			t.Errorf("code %q has status %d", code, status)
		}
	}
}

func TestWriteIsProblemJSON(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	problem.Write(rec, problem.ErrValidation.With("ciphertext must be standard base64").WithCause(errors.New("secret internals")))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	want := `{"type":"about:blank","title":"The request is not valid","status":400,"detail":"ciphertext must be standard base64","code":"validation_failed"}` + "\n"
	if rec.Body.String() != want {
		t.Errorf("body = %q, want %q", rec.Body.String(), want)
	}
	if strings.Contains(rec.Body.String(), "internals") {
		t.Error("the cause reached the body")
	}
}

func TestTheSameErrorGivesTheSameBytes(t *testing.T) {
	t.Parallel()

	a, b := httptest.NewRecorder(), httptest.NewRecorder()
	problem.Write(a, problem.ErrNotAvailable)
	problem.Write(b, problem.ErrNotAvailable)
	if a.Body.String() != b.Body.String() {
		t.Error("two answers differ")
	}
}

func TestHeadersOfTheErrorAreSent(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	e := *problem.ErrRateLimited
	e.Header = http.Header{"Retry-After": {"6"}}
	problem.Write(rec, &e)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "6" {
		t.Errorf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}

func TestDocumentedErrors(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"04.reference/4.errors.md", "de/04.reference/4.errors.md"} {
		data, err := fs.ReadFile(os.DirFS("../../docs"), path)
		if err != nil {
			t.Fatal(err)
		}
		page := string(data)
		if !strings.Contains(page, "```json\n"+string(problem.Bytes(problem.ErrNotAvailable))+"```") {
			t.Errorf("%s: unavailable response differs from the API", path)
		}
		for code, status := range problem.StatusByCode {
			row := fmt.Sprintf("| `%d` | `%s` |", status, code)
			if strings.Count(page, row) != 1 {
				t.Errorf("%s: expected one row starting with %s", path, row)
			}
		}
	}
}
