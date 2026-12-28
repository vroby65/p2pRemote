// SPDX-License-Identifier: AGPL-3.0
// Package webauth authenticates SDP using standard JWS EdDSA with pinned keys.
package webauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	jose "github.com/go-jose/go-jose/v4"
	"time"
)

const Protocol = "p2pRemote-sdp+jws"

type Envelope struct {
	Version int    `json:"v"`
	Kind    string `json:"kind"`
	Room    string `json:"room"`
	From    string `json:"from"`
	To      string `json:"to"`
	Nonce   string `json:"nonce"`
	Reply   string `json:"reply,omitempty"`
	Issued  int64  `json:"iat"`
	SDP     string `json:"sdp"`
}

func KeyID(key ed25519.PublicKey) string {
	hash := sha256.Sum256(key)
	return base64.RawURLEncoding.EncodeToString(hash[:])
}
func Nonce() string {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw[:])
}
func Load(cert, key string) (ed25519.PrivateKey, error) {
	identity, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return nil, err
	}
	private, ok := identity.PrivateKey.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("browser identity requires an Ed25519 key")
	}
	return private, nil
}
func Sign(key ed25519.PrivateKey, value Envelope) (string, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA, Key: jose.JSONWebKey{Key: key, KeyID: KeyID(key.Public().(ed25519.PublicKey))}}, (&jose.SignerOptions{}).WithType(Protocol))
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	signed, err := signer.Sign(raw)
	if err != nil {
		return "", err
	}
	return signed.CompactSerialize()
}
func Sender(token string) (string, error) {
	if len(token) > 512<<10 {
		return "", errors.New("SDP assertion too large")
	}
	signed, err := jose.ParseSigned(token, []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil {
		return "", err
	}
	if len(signed.Signatures) != 1 {
		return "", errors.New("one signature required")
	}
	return signed.Signatures[0].Header.KeyID, nil
}
func Verify(token string, key ed25519.PublicKey, room, to, kind, reply string, now time.Time) (Envelope, error) {
	var value Envelope
	if len(token) > 512<<10 {
		return value, errors.New("SDP assertion too large")
	}
	signed, err := jose.ParseSigned(token, []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil {
		return value, err
	}
	if len(signed.Signatures) != 1 || signed.Signatures[0].Protected.KeyID != KeyID(key) || signed.Signatures[0].Protected.ExtraHeaders["typ"] != Protocol {
		return value, errors.New("invalid protected identity header")
	}
	raw, err := signed.Verify(key)
	if err != nil {
		return value, err
	}
	if err = json.Unmarshal(raw, &value); err != nil {
		return value, err
	}
	nonce, err := base64.RawURLEncoding.DecodeString(value.Nonce)
	if err != nil || len(nonce) != 32 || value.Version != 1 || value.Kind != kind || value.Room != room || value.To != to || value.From != KeyID(key) || value.Reply != reply || len(value.SDP) > 256<<10 || value.SDP == "" || now.Unix()-value.Issued > 120 || value.Issued-now.Unix() > 120 {
		return Envelope{}, errors.New("SDP assertion binding or freshness check failed")
	}
	return value, nil
}
