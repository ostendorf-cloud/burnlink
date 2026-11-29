// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/govue/envconf"
)

// Mail is the relay the redeem mail goes through. The feature is off unless
// SMTPAddr is set: without it the service refuses a mail target and stores no
// address.
//
// Username and Password are credentials, each from its own variable or from
// the file named by the variable with a _FILE suffix. Neither value appears
// in an error or in String.
type Mail struct {
	// SMTPAddr is the relay's host:port, from MAIL_SMTP_ADDR. Empty turns the
	// mail off.
	SMTPAddr string
	// From is the sender address of every mail, from MAIL_FROM. It is required
	// when SMTPAddr is set.
	From string
	// ImplicitTLS speaks TLS from the first byte, as on port 465, from
	// MAIL_SMTP_IMPLICIT_TLS. The default is STARTTLS. Plain SMTP is not
	// offered.
	ImplicitTLS bool
	// Username and Password log in to the relay, from MAIL_SMTP_USERNAME and
	// MAIL_SMTP_PASSWORD or their _FILE twins. Empty means no login.
	Username string
	Password string
	// MaxPerHour caps the mails the whole application sends in an hour, from
	// MAIL_MAX_PER_HOUR. All pods share the count in the store.
	MaxPerHour int
	// BudgetKey is the HMAC key of the mail budget, from MAIL_BUDGET_KEY or
	// the file named by MAIL_BUDGET_KEY_FILE: 64 hex characters, which are 32
	// random bytes. Every pod needs the same key, so the same address maps to
	// the same counter. It is required when SMTPAddr is set, and it never
	// appears in an error or in String.
	BudgetKey [notify.BudgetKeyBytes]byte
}

// Enabled reports whether a relay is configured.
func (m Mail) Enabled() bool { return m.SMTPAddr != "" }

// String describes the mail settings without a credential, so a logged or
// printed Config never leaks one.
func (m Mail) String() string {
	return fmt.Sprintf("mail{enabled=%t implicit_tls=%t username_set=%t password_set=%t budget_key_set=%t max_per_hour=%d}",
		m.Enabled(), m.ImplicitTLS, m.Username != "", m.Password != "", m.BudgetKey != [notify.BudgetKeyBytes]byte{}, m.MaxPerHour)
}

// GoString keeps %#v from printing the credentials either.
func (m Mail) GoString() string { return m.String() }

// loadMail reads the mail variables and returns the problems it found
// appended to problems. A setting without MAIL_SMTP_ADDR is a mistake, not a
// quiet no op: an operator who set a sender expects mail to go out.
func loadMail(l *envconf.Loader, problems []error) (Mail, []error) {
	m := Mail{
		SMTPAddr:    l.String("MAIL_SMTP_ADDR", ""),
		From:        l.String("MAIL_FROM", ""),
		ImplicitTLS: l.Bool("MAIL_SMTP_IMPLICIT_TLS", false),
		Username:    l.SecretOrFile("MAIL_SMTP_USERNAME"),
		Password:    l.SecretOrFile("MAIL_SMTP_PASSWORD"),
		MaxPerHour:  l.Int("MAIL_MAX_PER_HOUR", notify.DefaultMailsPerHour, 1, 10000),
	}
	rawKey := l.SecretOrFile("MAIL_BUDGET_KEY")
	if !m.Enabled() {
		if m.From != "" || m.Username != "" || m.Password != "" || m.ImplicitTLS || rawKey != "" {
			problems = append(problems, errors.New("MAIL_*: set without MAIL_SMTP_ADDR, so the mail stays off"))
		}
		return m, problems
	}
	if err := validateAddr(m.SMTPAddr); err != nil {
		problems = append(problems, fmt.Errorf("MAIL_SMTP_ADDR: %w", err))
	}
	switch {
	case m.From == "":
		problems = append(problems, errors.New("MAIL_FROM: required when MAIL_SMTP_ADDR is set"))
	case notify.ValidateMail(m.From) != nil:
		// Not echoed: it is a plain address, but an error is a log line.
		problems = append(problems, errors.New("MAIL_FROM: must be a plain address like name@example.org"))
	}
	if (m.Username == "") != (m.Password == "") {
		problems = append(problems, errors.New("MAIL_SMTP_USERNAME and MAIL_SMTP_PASSWORD: set both or neither"))
	}
	switch key, ok := parseBudgetKey(rawKey); {
	case rawKey == "":
		problems = append(problems, errors.New("MAIL_BUDGET_KEY or MAIL_BUDGET_KEY_FILE: required when MAIL_SMTP_ADDR is set"))
	case !ok:
		// The value is never echoed: it is the key, or part of it.
		problems = append(problems, errors.New("MAIL_BUDGET_KEY: must be 64 hex characters, 32 random bytes, and not all zero"))
	default:
		m.BudgetKey = key
	}
	return m, problems
}

// parseBudgetKey decodes the hex form of the budget key. It refuses a wrong
// length, a character that is not hex and an all zero key, which is no key.
func parseBudgetKey(raw string) ([notify.BudgetKeyBytes]byte, bool) {
	var key [notify.BudgetKeyBytes]byte
	if len(raw) != 2*notify.BudgetKeyBytes {
		return key, false
	}
	if _, err := hex.Decode(key[:], []byte(raw)); err != nil {
		return [notify.BudgetKeyBytes]byte{}, false
	}
	return key, key != [notify.BudgetKeyBytes]byte{}
}
