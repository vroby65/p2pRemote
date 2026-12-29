// SPDX-License-Identifier: AGPL-3.0
package browserhost

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	jose "github.com/go-jose/go-jose/v4"
)

// The share link carries a revocable Ed25519 invitation key in its fragment.
// Signaling sees only signed SDP, never this private credential.
func readInvitation(dir string) (jose.JSONWebKey, error) {
	var key jose.JSONWebKey
	path := filepath.Join(dir, "invitation.json")
	info, err := os.Stat(path)
	if err != nil {
		return key, err
	}
	if info.Mode().Perm()&0077 != 0 {
		return key, errors.New("invitation.json must have mode 0600")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return key, err
	}
	if err = json.Unmarshal(raw, &key); err != nil {
		return key, err
	}
	if _, ok := key.Key.(ed25519.PrivateKey); !ok || !key.Valid() {
		return key, errors.New("invalid Ed25519 invitation key")
	}
	return key, nil
}

func Invitation(dir string, renew bool) (jose.JSONWebKey, error) {
	if !renew {
		key, err := readInvitation(dir)
		if !errors.Is(err, os.ErrNotExist) {
			return key, err
		}
	}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return jose.JSONWebKey{}, err
	}
	key := jose.JSONWebKey{Key: private, Algorithm: string(jose.EdDSA), Use: "sig"}
	raw, err := json.Marshal(key)
	if err != nil {
		return key, err
	}
	file, err := os.CreateTemp(dir, ".invitation-*")
	if err != nil {
		return key, err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(raw); err != nil {
		file.Close()
		return key, err
	}
	if err = file.Close(); err != nil {
		return key, err
	}
	err = os.Rename(file.Name(), filepath.Join(dir, "invitation.json"))
	return key, err
}

func (h *Host) ShareLink() (string, error) {
	key, err := Invitation(h.Dir, false)
	if err != nil {
		return "", err
	}
	credentials := make([]byte, 0, 3*ed25519.PublicKeySize)
	credentials = append(credentials, h.Key.Public().(ed25519.PublicKey)...)
	credentials = append(credentials, key.Key.(ed25519.PrivateKey).Seed()...)
	credentials = append(credentials, key.Public().Key.(ed25519.PublicKey)...)
	u, err := url.Parse(h.Config.ViewerURL)
	if err != nil {
		return "", err
	}
	fragment := url.Values{"k": {base64.RawURLEncoding.EncodeToString(credentials)}, "r": {h.Config.Room}}
	if h.Config.Signal != DefaultSignal {
		fragment.Set("signal", h.Config.Signal)
	}
	if h.Config.STUN != DefaultSTUN {
		fragment.Set("stun", h.Config.STUN)
	}
	u.Fragment = ""
	u.RawFragment = ""
	query := u.Query()
	query.Set("v", "0.2.1")
	u.RawQuery = query.Encode()
	return u.String() + "#" + fragment.Encode(), nil
}
