// SPDX-License-Identifier: Apache-2.0

package payload

import (
	"bytes"
	"crypto/ecdh"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const requestVectorsPath = "../../testdata/format/request-vectors.json"

type requestVector struct {
	Name                string        `json:"name"`
	OwnerPrivateKey     string        `json:"ownerPrivateKey"`
	OwnerPublicKey      string        `json:"ownerPublicKey"`
	EphemeralPrivateKey string        `json:"ephemeralPrivateKey"`
	EphemeralPublicKey  string        `json:"ephemeralPublicKey"`
	LinkKey             string        `json:"linkKey"`
	PayloadIV           string        `json:"payloadIv"`
	WrapIV              string        `json:"wrapIv"`
	Content             vectorContent `json:"content"`
	Sealed              string        `json:"sealed"`
}

type requestVectorFile struct {
	About   string          `json:"about"`
	Vectors []requestVector `json:"vectors"`
}

func loadRequestVectors(t *testing.T) requestVectorFile {
	t.Helper()
	raw, err := os.ReadFile(requestVectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	var f requestVectorFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	return f
}

func newRequestCodec(t *testing.T) *RequestCodec {
	t.Helper()
	c, err := NewRequestCodec()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func privateKey(t *testing.T, s string) *ecdh.PrivateKey {
	t.Helper()
	key, err := ecdh.P256().NewPrivateKey(mustHex(t, s))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func (v requestVector) content(t *testing.T) Content {
	t.Helper()
	return vector{Name: v.Name, Content: v.Content}.content(t)
}

func TestRequestVectors(t *testing.T) {
	file := loadRequestVectors(t)
	for i, v := range file.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			c := newRequestCodec(t)
			c.codec.rand = bytes.NewReader(mustHex(t, v.PayloadIV))
			c.rand = bytes.NewReader(mustHex(t, v.WrapIV))
			owner := privateKey(t, v.OwnerPrivateKey)
			ephemeral := privateKey(t, v.EphemeralPrivateKey)
			sealed, err := c.seal(owner.PublicKey().Bytes(), ephemeral, mustHex(t, v.LinkKey), v.content(t))
			if err != nil {
				t.Fatal(err)
			}
			if *update {
				file.Vectors[i].OwnerPublicKey = hex.EncodeToString(owner.PublicKey().Bytes())
				file.Vectors[i].EphemeralPublicKey = hex.EncodeToString(ephemeral.PublicKey().Bytes())
				file.Vectors[i].Sealed = EncodeBase64(sealed)
				return
			}
			if got := hex.EncodeToString(owner.PublicKey().Bytes()); got != v.OwnerPublicKey {
				t.Errorf("owner public key = %s", got)
			}
			if got := hex.EncodeToString(ephemeral.PublicKey().Bytes()); got != v.EphemeralPublicKey {
				t.Errorf("ephemeral public key = %s", got)
			}
			if got := EncodeBase64(sealed); got != v.Sealed {
				t.Errorf("sealed = %s", got)
			}
			opened, err := c.Open(owner, sealed)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(v.content(t), opened); diff != "" {
				t.Errorf("content (-want +got):\n%s", diff)
			}
		})
	}
	if *update {
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(file); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(requestVectorsPath, out.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSealAndOpen(t *testing.T) {
	t.Parallel()
	c := newRequestCodec(t)
	owner, err := c.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	content := Content{Kind: KindText, Text: "for your eyes"}
	first, err := c.Seal(owner.PublicKey().Bytes(), content)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.Seal(owner.PublicKey().Bytes(), content)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first[:c.headerBytes()], second[:c.headerBytes()]) {
		t.Error("two replies have the same ephemeral key and iv")
	}
	if c.Overhead() != 126 {
		t.Errorf("overhead = %d, want 126", c.Overhead())
	}
	opened, err := c.Open(owner, first)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(content, opened); diff != "" {
		t.Errorf("content (-want +got):\n%s", diff)
	}
}

func TestOpenRefuses(t *testing.T) {
	t.Parallel()
	c := newRequestCodec(t)
	v := loadRequestVectors(t).Vectors[0]
	owner := privateKey(t, v.OwnerPrivateKey)
	sealed, err := DecodeBase64(v.Sealed)
	if err != nil {
		t.Fatal(err)
	}
	other, err := c.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	flip := func(i int) []byte {
		out := slices.Clone(sealed)
		out[i] ^= 1
		return out
	}
	// Another point that is on the curve, so the refusal comes from the wrap.
	otherPoint := slices.Concat(sealed[:1], other.PublicKey().Bytes(), sealed[66:])
	offCurve := slices.Clone(sealed)
	offCurve[65] ^= 1

	tests := []struct {
		name   string
		key    *ecdh.PrivateKey
		sealed []byte
		want   error
	}{
		{"nothing", owner, nil, ErrMalformed},
		{"a short reply", owner, sealed[:125], ErrMalformed},
		{"no payload", owner, sealed[:126], ErrMalformed},
		{"another version", owner, flip(0), ErrUnsupported},
		{"another ephemeral key", owner, otherPoint, ErrFailed},
		{"a point off the curve", owner, offCurve, ErrMalformed},
		{"a changed iv", owner, flip(66), ErrFailed},
		{"a changed wrap", owner, flip(78), ErrFailed},
		{"a changed payload", owner, flip(len(sealed) - 1), ErrFailed},
		{"another owner key", other, sealed, ErrFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := c.Open(tt.key, tt.sealed); !errors.Is(err, tt.want) {
				t.Errorf("Open = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSealRefusesWhatIsNoPublicKey(t *testing.T) {
	t.Parallel()
	c := newRequestCodec(t)
	for _, key := range [][]byte{nil, make([]byte, 65), make([]byte, 33)} {
		if _, err := c.Seal(key, Content{Kind: KindText}); !errors.Is(err, ErrMalformed) {
			t.Errorf("Seal with %d bytes = %v, want ErrMalformed", len(key), err)
		}
	}
}
