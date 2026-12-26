// SPDX-License-Identifier: Apache-2.0

package payload

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// A sealed reply to a request link. apps/app/app/utils/request-crypto.ts is the other side, both
// read their constants from request-format.json, and testdata/format/request-vectors.json pins
// the bytes. See decisions/0004-a-reply-is-sealed-to-a-key-in-the-link.md.
//
// Layout, all binary:
//
//	version (1 byte) | ephemeral public key | iv | AES-256-GCM of the link key with its tag |
//	v1 payload
//
// Everything before the wrapped link key is its additional data.

//go:embed request-format.json
var requestFormatJSON []byte

// requestSpec mirrors request-format.json.
type requestSpec struct {
	Version           int    `json:"version"`
	Curve             string `json:"curve"`
	PublicKeyBytes    int    `json:"publicKeyBytes"`
	SharedSecretBytes int    `json:"sharedSecretBytes"`
	IVBytes           int    `json:"ivBytes"`
	TagBytes          int    `json:"tagBytes"`
	HKDF              struct {
		Hash string `json:"hash"`
		Info string `json:"info"`
	} `json:"hkdf"`
}

// RequestCodec seals and opens the replies of the format in request-format.json.
type RequestCodec struct {
	spec  requestSpec
	codec *Codec
	// rand is the source of the iv of the wrap. Only tests replace it.
	rand io.Reader
}

// NewRequestCodec reads request-format.json and checks it describes something this package can
// implement, as New does for format.json.
func NewRequestCodec() (*RequestCodec, error) {
	codec, err := New()
	if err != nil {
		return nil, err
	}
	var s requestSpec
	dec := json.NewDecoder(bytes.NewReader(requestFormatJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("read request format: %w", err)
	}
	switch {
	case s.Version < 1 || s.Version > 255:
		return nil, errors.New("request format: version must fit one byte")
	case s.Curve != "P-256" || s.PublicKeyBytes != 65 || s.SharedSecretBytes != 32:
		return nil, errors.New("request format: only P-256 with uncompressed points is implemented")
	case s.IVBytes != 12 || s.TagBytes != 16:
		return nil, errors.New("request format: iv and tag must be 12 and 16 bytes")
	case s.HKDF.Hash != "SHA-256":
		return nil, errors.New("request format: only SHA-256 is implemented")
	case s.HKDF.Info == "":
		return nil, errors.New("request format: hkdf info must not be empty")
	}
	return &RequestCodec{spec: s, codec: codec, rand: rand.Reader}, nil
}

// headerBytes is the length of everything before the wrapped link key.
func (c *RequestCodec) headerBytes() int { return 1 + c.spec.PublicKeyBytes + c.spec.IVBytes }

// Overhead is how many bytes a sealed reply is longer than its payload.
func (c *RequestCodec) Overhead() int {
	return c.headerBytes() + c.codec.KeyBytes() + c.spec.TagBytes
}

// GenerateKey returns a fresh key pair of an owner. Every request has its own.
func (c *RequestCodec) GenerateKey() (*ecdh.PrivateKey, error) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate key pair: %w", err)
	}
	return key, nil
}

// Seal returns a reply that holds content and that only the private key of ownerPublic opens.
func (c *RequestCodec) Seal(ownerPublic []byte, content Content) ([]byte, error) {
	ephemeral, err := c.GenerateKey()
	if err != nil {
		return nil, err
	}
	linkKey, err := c.codec.GenerateKey()
	if err != nil {
		return nil, err
	}
	defer clear(linkKey)
	return c.seal(ownerPublic, ephemeral, linkKey, content)
}

// seal takes the ephemeral key and the link key from the caller, for the vectors.
func (c *RequestCodec) seal(ownerPublic []byte, ephemeral *ecdh.PrivateKey, linkKey []byte, content Content) ([]byte, error) {
	owner, err := ecdh.P256().NewPublicKey(ownerPublic)
	if err != nil {
		return nil, fmt.Errorf("%w: not a public key", ErrMalformed)
	}
	inner, err := c.codec.Encrypt(content, linkKey, "")
	if err != nil {
		return nil, err
	}
	iv := make([]byte, c.spec.IVBytes)
	if _, err := io.ReadFull(c.rand, iv); err != nil {
		return nil, fmt.Errorf("read iv: %w", err)
	}
	ephemeralPublic := ephemeral.PublicKey().Bytes()
	aead, err := c.wrappingKey(ephemeral, owner, ephemeralPublic, ownerPublic)
	if err != nil {
		return nil, err
	}
	head := []byte{byte(c.spec.Version)} //nolint:gosec // NewRequestCodec checks that the version fits one byte.
	head = append(head, ephemeralPublic...)
	head = append(head, iv...)
	return append(aead.Seal(slices.Clone(head), iv, linkKey, head), inner...), nil
}

// Open returns the content of a sealed reply. A failure wraps one of ErrMalformed,
// ErrUnsupported or ErrFailed.
func (c *RequestCodec) Open(owner *ecdh.PrivateKey, sealed []byte) (Content, error) {
	if len(sealed) < 1 {
		return Content{}, fmt.Errorf("%w: reply too short", ErrMalformed)
	}
	if int(sealed[0]) != c.spec.Version {
		return Content{}, fmt.Errorf("%w: unknown reply version", ErrUnsupported)
	}
	if len(sealed) < c.Overhead() {
		return Content{}, fmt.Errorf("%w: reply too short", ErrMalformed)
	}
	ephemeralPublic := sealed[1 : 1+c.spec.PublicKeyBytes]
	ephemeral, err := ecdh.P256().NewPublicKey(ephemeralPublic)
	if err != nil {
		return Content{}, fmt.Errorf("%w: not a public key", ErrMalformed)
	}
	head := sealed[:c.headerBytes()]
	aead, err := c.wrappingKey(owner, ephemeral, ephemeralPublic, owner.PublicKey().Bytes())
	if err != nil {
		return Content{}, err
	}
	linkKey, err := aead.Open(nil, head[len(head)-c.spec.IVBytes:], sealed[c.headerBytes():c.Overhead()], head)
	if err != nil {
		return Content{}, ErrFailed
	}
	defer clear(linkKey)
	inner := sealed[c.Overhead():]
	needs, err := c.codec.NeedsPassphrase(inner)
	if err != nil {
		return Content{}, err
	}
	if needs {
		return Content{}, fmt.Errorf("%w: a reply has no passphrase", ErrUnsupported)
	}
	return c.codec.Decrypt(inner, linkKey, "")
}

// wrappingKey derives the key around the link key from the ECDH output of the two keys. The salt
// names both public keys, the ephemeral one first.
func (c *RequestCodec) wrappingKey(private *ecdh.PrivateKey, public *ecdh.PublicKey, ephemeralPublic, ownerPublic []byte) (cipher.AEAD, error) {
	shared, err := private.ECDH(public)
	if err != nil {
		return nil, fmt.Errorf("agree on a key: %w", err)
	}
	defer clear(shared)
	key, err := hkdf.Key(sha256.New, shared, slices.Concat(ephemeralPublic, ownerPublic), c.spec.HKDF.Info, 32)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}
	return aead, nil
}
