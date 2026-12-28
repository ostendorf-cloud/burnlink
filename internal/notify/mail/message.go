// SPDX-License-Identifier: Apache-2.0

// The message builder is cut from ostendorf-cloud/ostendorf.dev, internal/mail/message.go
// (Apache-2.0).

package mail

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/mail"
	"net/netip"
	"regexp"
	"strings"
	"time"
)

const (
	maxAddressBytes   = 254
	maxLocalPartBytes = 64
	maxNameBytes      = 200
)

const displayName = "Burnlink"

// subject is plain ASCII, so it needs no encoding.
const subject = "Your " + displayName + " link was opened / Dein " + displayName + "-Link wurde aufgerufen"

// text is the whole mail, in English and then in German, because the language of the reader is not
// known. Nothing in it comes from a sender.
const text = `A ` + displayName + ` link for which this address was entered has been opened.
Time: %[1]s

If you did not ask for this message, you can ignore it.

--

Ein ` + displayName + `-Link, für den diese Adresse eingetragen wurde, wurde geöffnet.
Zeitpunkt: %[1]s

Wenn du diese Nachricht nicht angefordert hast, kannst du sie ignorieren.
`

var addrSpec = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+(\\.[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+)*" +
	"@[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$")

// ValidAddress reports whether s is one bare ASCII address: no display name, no quoted local part,
// no IP literal and no line break.
func ValidAddress(s string) bool {
	if len(s) > maxAddressBytes || !addrSpec.MatchString(s) {
		return false
	}
	local, domain, _ := strings.Cut(s, "@")
	if _, err := netip.ParseAddr(domain); err == nil {
		return false
	}
	return len(local) <= maxLocalPartBytes
}

// ParseFrom reads the sender of the mails: one address, with or without an ASCII name. The error
// holds nothing of s.
func ParseFrom(s string) (*mail.Address, error) {
	errFrom := errors.New("must be one address, with or without a name, in ASCII")
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7e {
			return nil, errFrom
		}
	}
	a, err := mail.ParseAddress(s)
	if err != nil || !ValidAddress(a.Address) || len(a.Name) > maxNameBytes {
		return nil, errFrom
	}
	return a, nil
}

// build returns the bytes of the mail to one address that ValidAddress accepts.
func build(from *mail.Address, to string, opened, now time.Time, random io.Reader) ([]byte, error) {
	var id [16]byte
	if _, err := io.ReadFull(random, id[:]); err != nil {
		return nil, fmt.Errorf("mail: message id: %w", err)
	}
	_, domain, _ := strings.Cut(from.Address, "@")

	var buf bytes.Buffer
	for _, h := range [][2]string{
		{"From", from.String()},
		{"To", "<" + to + ">"},
		{"Subject", subject},
		{"Date", now.UTC().Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id[:]) + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		buf.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	buf.WriteString("\r\n")

	qp := quotedprintable.NewWriter(&buf)
	if _, err := fmt.Fprintf(qp, text, opened.UTC().Format("2006-01-02 15:04 UTC")); err != nil {
		return nil, fmt.Errorf("mail: encode body: %w", err)
	}
	if err := qp.Close(); err != nil {
		return nil, fmt.Errorf("mail: encode body: %w", err)
	}
	return buf.Bytes(), nil
}
