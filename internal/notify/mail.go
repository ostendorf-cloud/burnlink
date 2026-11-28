// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// MaxMailBytes is the longest mail address accepted, the limit of an SMTP
// path.
const MaxMailBytes = 254

// mailPrefix marks a stored target as a mail address. A webhook target always
// starts with "https://", so the two cannot be confused.
const mailPrefix = "mailto:"

var (
	// ErrInvalidMail is returned by ValidateMail for an address that is not
	// acceptable. The error carries no part of the address: it can reach a log.
	ErrInvalidMail = errors.New("notify: invalid mail address")
	// ErrMailDisabled is returned when a mail target is asked for and no mail
	// sender is configured.
	ErrMailDisabled = errors.New("notify: mail is not enabled")
)

// MailTarget returns the stored form of a mail address. The result is what
// Notify takes as its target.
func MailTarget(addr string) string { return mailPrefix + addr }

// ValidateMail checks a sender supplied mail address before it is stored. The
// grammar is deliberately smaller than RFC 5322: a plain addr-spec of ASCII
// characters, with no display name, comment, quoted local part, address
// literal, routing character or internationalised name. What it refuses is
// also what could carry a line break or a command into the mail dialogue.
//
// An address passes when it is at most MaxMailBytes, its local part is 1 to 64
// characters of letters, digits, "_", "+" and "-", with dots only between
// them, and its domain has at least two labels of letters, digits and inner
// hyphens, the last one not all digits.
func ValidateMail(raw string) error {
	if raw == "" || len(raw) > MaxMailBytes {
		return ErrInvalidMail
	}
	local, domain, ok := strings.Cut(raw, "@")
	if !ok || strings.Contains(domain, "@") {
		return ErrInvalidMail
	}
	if !validLocal(local) || !validDomain(domain) {
		return ErrInvalidMail
	}
	return nil
}

func validLocal(s string) bool {
	if s == "" || len(s) > 64 || s[0] == '.' || s[len(s)-1] == '.' || strings.Contains(s, "..") {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '.', c == '_', c == '+', c == '-':
		default:
			return false
		}
	}
	return true
}

func validDomain(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for i := range len(l) {
			c := l[i]
			switch {
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-':
			default:
				return false
			}
		}
	}
	// A last label of digits only is an IPv4 literal in disguise.
	last := labels[len(labels)-1]
	return strings.Trim(last, "0123456789") != ""
}

// domainOf returns the part of a validated address after the "@".
func domainOf(addr string) string {
	_, domain, _ := strings.Cut(addr, "@")
	return domain
}

// buildMessage writes the whole mail: headers and a fixed text that carries
// the id and the time and nothing else about the secret. It names no reader,
// holds no link and loads nothing. The Message-ID uses the sender's own
// domain, so no host name of this server enters a header.
//
// from and to are validated addresses and id is a canonical id, so no value
// here can hold a line break.
func buildMessage(from, to, site, id string, redeemedAt, now time.Time) []byte {
	var random [16]byte
	// Since Go 1.24 Read never returns an error and always fills the slice.
	_, _ = rand.Read(random[:])
	headers := []string{
		"From: burnlink <" + from + ">",
		"To: <" + to + ">",
		"Subject: A burnlink was opened",
		"Date: " + now.UTC().Format(time.RFC1123Z),
		"Message-ID: <" + hex.EncodeToString(random[:]) + "@" + domainOf(from) + ">",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=us-ascii",
		"Content-Transfer-Encoding: 7bit",
		"Auto-Submitted: auto-generated",
	}
	body := []string{
		"A link you created on " + site + " was opened.",
		"",
		"Link id: " + id,
		"Opened at: " + redeemedAt.UTC().Format(time.RFC3339),
		"",
		"Someone entered this address as the notification target when creating",
		"the link. This mail holds nothing from the secret and nothing about who",
		"opened it. The service no longer stores your address. You get no further",
		"mail for this link. If you did not expect this mail, ignore it.",
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + strings.Join(body, "\r\n") + "\r\n")
}
