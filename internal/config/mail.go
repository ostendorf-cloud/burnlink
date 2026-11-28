// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package config

import (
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
	// MaxPerHour caps the mails one pod sends in an hour, from
	// MAIL_MAX_PER_HOUR.
	MaxPerHour int
}

// Enabled reports whether a relay is configured.
func (m Mail) Enabled() bool { return m.SMTPAddr != "" }

// String describes the mail settings without a credential, so a logged or
// printed Config never leaks one.
func (m Mail) String() string {
	return fmt.Sprintf("mail{enabled=%t implicit_tls=%t username_set=%t password_set=%t max_per_hour=%d}",
		m.Enabled(), m.ImplicitTLS, m.Username != "", m.Password != "", m.MaxPerHour)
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
	if !m.Enabled() {
		if m.From != "" || m.Username != "" || m.Password != "" || m.ImplicitTLS {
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
	return m, problems
}
