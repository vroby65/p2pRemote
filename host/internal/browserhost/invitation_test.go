// SPDX-License-Identifier: AGPL-3.0
package browserhost

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vroby65/p2pRemote/host/internal/webauth"
)

func TestInvitationAuthorizesLinkHolderAndRevokesOldLink(t *testing.T) {
	dir := t.TempDir()
	key, err := Invitation(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Invitation(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	pub := key.Public().Key.(ed25519.PublicKey)
	if webauth.KeyID(pub) != webauth.KeyID(again.Public().Key.(ed25519.PublicKey)) {
		t.Fatal("opening the dialog must preserve a running invitation")
	}
	h := &Host{Dir: dir, Key: key.Key.(ed25519.PrivateKey), Config: Config{Signal: "https://signal.example", Room: "test", ViewerURL: "https://viewer.example/project/"}}
	link, err := h.ShareLink()
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link)
	fragment, _ := url.ParseQuery(u.Fragment)
	if u.Query().Get("invite") != "" || u.Query().Get("v") != "0.2.1" || fragment.Get("invite") == "" || u.Path != "/project/" {
		t.Fatal("credential must stay in the URL fragment")
	}
	raw, err := base64.RawURLEncoding.DecodeString(fragment.Get("invite"))
	if err != nil {
		t.Fatal(err)
	}
	var jwk map[string]string
	if json.Unmarshal(raw, &jwk) != nil || jwk["d"] == "" || jwk["crv"] != "Ed25519" {
		t.Fatal("standard private invitation JWK missing")
	}
	id := webauth.KeyID(pub)
	accepted, err := h.Authorized(id)
	if err != nil {
		t.Fatal(err)
	}
	assertion := webauth.Envelope{Version: 1, Kind: "offer", Room: "test", From: id, To: "host", Nonce: webauth.Nonce(), Issued: time.Now().Unix(), SDP: "fingerprint-bound SDP"}
	signed, err := webauth.Sign(key.Key.(ed25519.PrivateKey), assertion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = webauth.Verify(signed, accepted, "test", "host", "offer", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err = h.Authorized("room-knowledge-alone"); err == nil {
		t.Fatal("room knowledge granted access")
	}
	legacy, _ := json.Marshal([]string{base64.RawURLEncoding.EncodeToString(pub)})
	if err := os.WriteFile(filepath.Join(dir, "authorized.json"), legacy, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Invitation(dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err = h.Authorized(id); err == nil {
		t.Fatal("old invitation survived revocation")
	}
	info, _ := os.Stat(filepath.Join(dir, "invitation.json"))
	if info.Mode().Perm() != 0600 {
		t.Fatal("invitation file is not private")
	}
}
