// SPDX-License-Identifier: AGPL-3.0
package browserhost

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/pion/webrtc/v4"
	"github.com/vroby65/p2pRemote/host/internal/webauth"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStreamingHTTPOverDataChannel(t *testing.T) {
	payload := bytes.Repeat([]byte("streaming-fixture-"), 20000)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-TailRemote-Local") != "local-test-capability" {
			t.Error("capability missing")
		}
		body, e := io.ReadAll(r.Body)
		if e != nil || !bytes.Equal(body, payload) {
			t.Error("upload body mismatch", e)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(body)
	}))
	defer backend.Close()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	dir := t.TempDir()
	keys, _ := json.Marshal([]string{base64.RawURLEncoding.EncodeToString(pub)})
	os.WriteFile(filepath.Join(dir, "authorized.json"), keys, 0600)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	create := func() *webrtc.PeerConnection {
		var s webrtc.SettingEngine
		s.DetachDataChannels()
		s.EnableDataChannelBlockWrite(true)
		pc, e := webrtc.NewAPI(webrtc.WithSettingEngine(s)).NewPeerConnection(webrtc.Configuration{})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { pc.Close() })
		return pc
	}
	server, client := create(), create()
	p := &peer{host: &Host{Dir: dir, LocalKey: "local-test-capability", nativeURL: backend.URL, client: backend.Client()}, ctx: ctx, viewerID: webauth.KeyID(pub), sessions: map[string]bool{}}
	server.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnOpen(func() {
			raw, e := dc.DetachWithDeadline()
			if e != nil {
				t.Error(e)
				return
			}
			go p.serveHTTP(raw)
		})
	})
	result := make(chan error, 1)
	dc, e := client.CreateDataChannel("p2p-http", nil)
	if e != nil {
		t.Fatal(e)
	}
	dc.OnOpen(func() {
		raw, e := dc.DetachWithDeadline()
		if e != nil {
			result <- e
			return
		}
		go func() {
			defer raw.Close()
			raw.SetReadDeadline(time.Now().Add(10 * time.Second))
			raw.SetWriteDeadline(time.Now().Add(10 * time.Second))
			meta, _ := json.Marshal(requestMeta{Method: "POST", Path: "/api/test-stream", Length: int64(len(payload))})
			raw.Write(append([]byte{0}, meta...))
			var buf [65536]byte
			for offset := 0; offset < len(payload); offset += packetSize {
				end := min(offset+packetSize, len(payload))
				if _, e = raw.Write(append([]byte{1}, payload[offset:end]...)); e != nil {
					result <- e
					return
				}
				n, e := raw.Read(buf[:])
				if e != nil || n != 1 || buf[0] != 3 {
					result <- fmt.Errorf("missing upload credit: %v", e)
					return
				}
			}
			raw.Write([]byte{2})
			var response []byte
			headers := false
			for {
				n, e := raw.Read(buf[:])
				if e != nil {
					result <- e
					return
				}
				switch buf[0] {
				case 0:
					headers = true
				case 1:
					response = append(response, buf[1:n]...)
					raw.Write([]byte{4})
				case 2:
					if !headers || !bytes.Equal(response, payload) {
						result <- fmt.Errorf("download mismatch")
					} else {
						result <- nil
					}
					return
				}
			}
		}()
	})
	offer, e := client.CreateOffer(nil)
	if e != nil {
		t.Fatal(e)
	}
	gc := webrtc.GatheringCompletePromise(client)
	client.SetLocalDescription(offer)
	select {
	case <-gc:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if e = server.SetRemoteDescription(*client.LocalDescription()); e != nil {
		t.Fatal(e)
	}
	answer, e := server.CreateAnswer(nil)
	if e != nil {
		t.Fatal(e)
	}
	gs := webrtc.GatheringCompletePromise(server)
	server.SetLocalDescription(answer)
	select {
	case <-gs:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if e = client.SetRemoteDescription(*server.LocalDescription()); e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-result:
		if e != nil {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
