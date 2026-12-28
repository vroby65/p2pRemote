// SPDX-License-Identifier: AGPL-3.0
package identity

import (
	"crypto/tls"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) (string, string) {
	t.Helper()
	d := t.TempDir()
	cert, key := filepath.Join(d, name+".pem"), filepath.Join(d, name+".key")
	if err := Generate(cert, key); err != nil {
		t.Fatal(err)
	}
	return cert, key
}
func TestMutualTLS(t *testing.T) {
	ac, ak := fixture(t, "a")
	bc, bk := fixture(t, "b")
	cc, _ := fixture(t, "untrusted")
	for _, tc := range []struct {
		name, authorized string
		ok               bool
	}{{"authorized", ac, true}, {"wrong identity", cc, false}} {
		t.Run(tc.name, func(t *testing.T) {
			a, e := Config(ac, ak, bc)
			if e != nil {
				t.Fatal(e)
			}
			b, e := Config(bc, bk, tc.authorized)
			if e != nil {
				t.Fatal(e)
			}
			x, y := net.Pipe()
			defer x.Close()
			defer y.Close()
			x.SetDeadline(time.Now().Add(2 * time.Second))
			y.SetDeadline(time.Now().Add(2 * time.Second))
			server, client := tls.Server(x, a), tls.Client(y, b)
			done := make(chan error, 1)
			go func() {
				e := server.Handshake()
				if e == nil {
					_, e = server.Write([]byte("OK"))
				}
				done <- e
			}()
			e = client.Handshake()
			if e == nil {
				buf := make([]byte, 2)
				_, e = client.Read(buf)
				if e == nil && string(buf) != "OK" {
					t.Fatal("wrong data")
				}
			}
			se := <-done
			if tc.ok && (e != nil || se != nil) {
				t.Fatalf("mutual TLS failed: client=%v server=%v", e, se)
			}
			if !tc.ok && e == nil && se == nil {
				t.Fatal("untrusted identity accepted")
			}
		})
	}
}
func TestIdentityNotOverwritten(t *testing.T) {
	c, k := fixture(t, "a")
	before, _ := os.ReadFile(k)
	if err := Generate(c, k); err == nil {
		t.Fatal("existing key overwritten")
	}
	after, _ := os.ReadFile(k)
	if string(before) != string(after) {
		t.Fatal("key changed")
	}
	info, _ := os.Stat(k)
	if info.Mode().Perm() != 0600 {
		t.Fatal("private key permissions")
	}
}
