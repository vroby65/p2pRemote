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
	if u.Query().Get("k") != "" || u.Path != "/project/" || fragment.Get("r") != "test" ||
		fragment.Get("signal") != "https://signal.example" || !fragment.Has("stun") {
		t.Fatal("compact invitation fields are missing or outside the fragment")
	}
	raw, err := base64.RawURLEncoding.DecodeString(fragment.Get("k"))
	if err != nil || len(raw) != 96 ||
		string(raw[:32]) != string(h.Key.Public().(ed25519.PublicKey)) ||
		string(raw[32:64]) != string(key.Key.(ed25519.PrivateKey).Seed()) ||
		string(raw[64:]) != string(pub) {
		t.Fatal("compact invitation did not preserve the current keys")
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
