// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/govue/operator"
)

var requiredOperatorVariables = []string{
	operator.EnvName,
	operator.EnvStreet,
	operator.EnvPostalCode,
	operator.EnvCity,
	operator.EnvEmail,
}

func TestLoadReadsTheOperatorFromTheEnvironment(t *testing.T) {
	t.Parallel()

	cfg, err := Load(env(withStore(map[string]string{
		operator.EnvCountry: "Exampleland",
		operator.EnvPhone:   "+00 000 000000",
		operator.EnvVATID:   "XX000000000",
	})))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	want := operator.Operator{
		Name:       fixtureOperator[operator.EnvName],
		Street:     fixtureOperator[operator.EnvStreet],
		PostalCode: fixtureOperator[operator.EnvPostalCode],
		City:       fixtureOperator[operator.EnvCity],
		Email:      fixtureOperator[operator.EnvEmail],
		Country:    "Exampleland",
		Phone:      "+00 000 000000",
		VATID:      "XX000000000",
	}
	if cfg.Operator != want {
		t.Error("Operator differs from the environment")
	}
}

func TestLoadLeavesAnUnsetOptionalOperatorValueEmpty(t *testing.T) {
	t.Parallel()

	cfg, err := Load(env(withStore(nil)))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	if o := cfg.Operator; o.Country != "" || o.Phone != "" || o.VATID != "" {
		t.Error("an unset optional operator value is not empty")
	}
}

func TestLoadRefusesAMissingRequiredOperatorValue(t *testing.T) {
	t.Parallel()

	for _, variable := range requiredOperatorVariables {
		t.Run(variable, func(t *testing.T) {
			t.Parallel()

			_, err := Load(env(withStore(map[string]string{variable: ""})))

			assertFieldError(t, err, variable, operator.ErrRequired)
		})
	}
}

func TestLoadRefusesAPlaceholderOperatorValue(t *testing.T) {
	t.Parallel()

	for _, placeholder := range []string{"[Postal address]", "TODO", "changeme"} {
		t.Run(placeholder, func(t *testing.T) {
			t.Parallel()

			_, err := Load(env(withStore(map[string]string{operator.EnvStreet: placeholder})))

			assertFieldError(t, err, operator.EnvStreet, operator.ErrPlaceholder)
			if err != nil && strings.Contains(err.Error(), placeholder) {
				t.Errorf("Load() error quotes the value: %q", err)
			}
		})
	}
}

func TestLoadRefusesAnOperatorEmailThatIsNoAddress(t *testing.T) {
	t.Parallel()

	_, err := Load(env(withStore(map[string]string{operator.EnvEmail: "not-an-address"})))

	assertFieldError(t, err, operator.EnvEmail, operator.ErrInvalidEmail)
}

func TestLoadReportsEveryOperatorProblemAtOnce(t *testing.T) {
	t.Parallel()

	missing := map[string]string{}
	for _, variable := range requiredOperatorVariables {
		missing[variable] = ""
	}
	missing["LOG_LEVEL"] = "verbose"

	_, err := Load(env(withStore(missing)))

	for _, variable := range requiredOperatorVariables {
		assertFieldError(t, err, variable, operator.ErrRequired)
	}
	// The logging error names the setting by its own words, not by the variable.
	if err == nil || !strings.Contains(err.Error(), "unknown log level") {
		t.Errorf("Load() error = %v, want it to name the other mistake as well", err)
	}
}

func TestConfigPrintsNoOperatorValue(t *testing.T) {
	t.Parallel()

	cfg, err := Load(env(withStore(nil)))
	if err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}

	for _, verb := range []string{"%v", "%+v", "%#v"} {
		printed := fmt.Sprintf(verb, cfg)
		for variable, value := range fixtureOperator {
			if strings.Contains(printed, value) {
				t.Errorf("%s of Config shows the value of %s", verb, variable)
			}
		}
	}
}

// assertFieldError fails unless err holds a *operator.FieldError for variable
// that wraps rule.
func assertFieldError(t *testing.T, err error, variable string, rule error) {
	t.Helper()

	for _, fe := range fieldErrors(err) {
		if fe.Variable == variable && errors.Is(fe, rule) {
			return
		}
	}
	t.Errorf("Load() error = %v, want a field error for %s wrapping %v", err, variable, rule)
}

// fieldErrors collects every *operator.FieldError in err, however deep the
// joins and wraps go. errors.As alone finds only the first one, so the walk
// inspects the error as a plain value to follow every Unwrap method.
func fieldErrors(err error) []*operator.FieldError {
	var node any = err
	switch e := node.(type) {
	case nil:
		return nil
	case *operator.FieldError:
		return []*operator.FieldError{e}
	case interface{ Unwrap() []error }:
		var out []*operator.FieldError
		for _, inner := range e.Unwrap() {
			out = append(out, fieldErrors(inner)...)
		}
		return out
	case interface{ Unwrap() error }:
		return fieldErrors(e.Unwrap())
	}
	return nil
}
