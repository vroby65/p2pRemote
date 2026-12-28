// SPDX-License-Identifier: AGPL-3.0
package webauth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"os/exec"
	"testing"
	"time"
)

func TestSignedSDPBinding(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	offer := Envelope{Version: 1, Kind: "offer", Room: "test-room", From: KeyID(pub), To: "host-key", Nonce: Nonce(), Issued: now.Unix(), SDP: "v=0\r\na=fingerprint:sha-256 example\r\n"}
	raw, err := Sign(key, offer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Verify(raw, pub, "test-room", "host-key", "offer", "", now); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, room, to, kind, reply string
		pub                         ed25519.PublicKey
		now                         time.Time
	}{{"wrong key", "test-room", "host-key", "offer", "", other, now}, {"other room", "another-room", "host-key", "offer", "", pub, now}, {"other audience", "test-room", "other-host", "offer", "", pub, now}, {"other kind", "test-room", "host-key", "answer", "", pub, now}, {"expired", "test-room", "host-key", "offer", "", pub, now.Add(3 * time.Minute)}, {"wrong offer binding", "test-room", "host-key", "offer", "another-offer", pub, now}} {
		t.Run(tc.name, func(t *testing.T) {
			if _, e := Verify(raw, tc.pub, tc.room, tc.to, tc.kind, tc.reply, tc.now); e == nil {
				t.Fatal("unauthorized assertion accepted")
			}
		})
	}
}

func TestBrowserJWSInterop(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node needed for Web Crypto interoperability")
	}
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	value := Envelope{Version: 1, Kind: "offer", Room: "interop", From: KeyID(pub), To: "host", Nonce: Nonce(), Issued: time.Now().Unix(), SDP: "v=0\r\na=fingerprint:sha-256 fixture\r\n"}
	token, err := Sign(key, value)
	if err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal(map[string]any{"token": token, "public": base64.RawURLEncoding.EncodeToString(pub), "private": base64.RawURLEncoding.EncodeToString(pkcs8)})
	script := `import fs from 'node:fs';
 const source=fs.readFileSync('../../../web/p2p/auth.js');
 const auth=await import('data:text/javascript;base64,'+source.toString('base64'));
 const input=JSON.parse(fs.readFileSync(0,'utf8'));
 const pub=auth.decode(input.public);
 const value=await auth.verify(input.token,pub,{room:'interop',to:'host',kind:'offer'});
 const key=await crypto.subtle.importKey('pkcs8',auth.decode(input.private),'Ed25519',false,['sign']);
 process.stdout.write(await auth.sign(key,pub,value));`
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", script)
	cmd.Stdin = bytes.NewReader(input)
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("Web Crypto interoperability failed: %v", err)
	}
	if _, err = Verify(string(raw), pub, "interop", "host", "offer", "", time.Now()); err != nil {
		t.Fatal(err)
	}
}
