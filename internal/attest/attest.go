// Package attest houdt de ondertekening gescheiden van de webserver. De
// verifier kent uitsluitend de vooraf ingestelde publieke sleutel.
package attest

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

const Schema = "lds.signature/v1"

type Document struct {
	Schema    string `json:"schema"`
	KeyID     string `json:"key_id"`
	Purpose   string `json:"purpose"`
	Digest    string `json:"sha256"`
	Signature string `json:"signature"`
}

func (d Document) payload() []byte {
	return []byte(d.Schema + "\n" + d.Purpose + "\n" + d.KeyID + "\n" + d.Digest + "\n")
}
func Hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func enc(b []byte) string  { return base64.RawStdEncoding.EncodeToString(b) }

func Keys() (string, string, error) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return "", "", e
	}
	return "lds-pub-v1." + enc(pub), "lds-seed-v1." + enc(priv.Seed()), nil
}
func parse(s, prefix string, n int) ([]byte, error) {
	raw, ok := strings.CutPrefix(strings.TrimSpace(s), prefix)
	b, e := base64.RawStdEncoding.Strict().DecodeString(raw)
	if !ok || e != nil || len(b) != n || enc(b) != raw {
		return nil, errors.New("onjuiste sleutelindeling")
	}
	return b, nil
}
func Public(s string) (ed25519.PublicKey, error) {
	return parse(s, "lds-pub-v1.", ed25519.PublicKeySize)
}
func valid(purpose, hash string) bool {
	if purpose != "release" && purpose != "inventaris" {
		return false
	}
	b, e := hex.DecodeString(hash)
	return e == nil && len(b) == sha256.Size && hex.EncodeToString(b) == hash
}

func Sign(secret, purpose, hash string) (Document, error) {
	seed, e := parse(secret, "lds-seed-v1.", ed25519.SeedSize)
	if e != nil || !valid(purpose, hash) {
		return Document{}, errors.New("ongeldig ondertekenverzoek")
	}
	defer clear(seed)
	key := ed25519.NewKeyFromSeed(seed)
	defer clear(key)
	d := Document{Schema: Schema, Purpose: purpose, KeyID: Hash(key.Public().(ed25519.PublicKey)), Digest: hash}
	d.Signature = enc(ed25519.Sign(key, d.payload()))
	return d, nil
}

func Verify(pub ed25519.PublicKey, purpose, hash string, d Document) bool {
	if len(pub) != ed25519.PublicKeySize || !valid(purpose, hash) || d.Schema != Schema || d.Purpose != purpose || d.KeyID != Hash(pub) || d.Digest != hash {
		return false
	}
	sig, e := base64.RawStdEncoding.Strict().DecodeString(d.Signature)
	return e == nil && d.Signature == enc(sig) && ed25519.Verify(pub, d.payload(), sig)
}

func Read(r io.Reader) (Document, error) {
	var d Document
	b, e := io.ReadAll(io.LimitReader(r, 4097))
	if e != nil || len(b) > 4096 {
		return d, errors.New("ongeldige lengte van de handtekening")
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		return d, errors.New("ongeldige handtekening")
	}
	return d, nil
}
