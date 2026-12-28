// SPDX-License-Identifier: AGPL-3.0
package signal

import (
	"context"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for _, raw := range []string{`42["addPeer",{"peer_id":"a","should_create_offer":true}]`, `42["sessionDescription",{"session_description":{"type":"offer","sdp":"v=0"}}]`} {
		e, err := Parse([]byte(raw))
		if err != nil || e.Name == "" {
			t.Fatalf("%v", err)
		}
	}
	for _, raw := range []string{`42[]`, `42["x"]`, `42[1,{}]`, `42["x",{},{}]`, `bad`} {
		if _, e := Parse([]byte(raw)); e == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}
func TestRefusePlainHTTP(t *testing.T) {
	if _, e := Dial(context.Background(), "http://example.org"); e == nil {
		t.Fatal("insecure signaling accepted")
	}
}

// Exercise actual WebSocket framing and the server-driven Engine.IO heartbeat.
func TestHeartbeatAndJoin(t *testing.T) {
	errors := make(chan error, 1)
	up := websocket.Upgrader{}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("EIO") != "4" || r.URL.Query().Get("transport") != "websocket" {
			t.Error("wrong handshake query")
		}
		c, e := up.Upgrade(w, r, nil)
		if e != nil {
			errors <- e
			return
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(time.Second))
		c.WriteMessage(1, []byte(`0{"sid":"test","pingInterval":25000,"pingTimeout":20000}`))
		_, raw, e := c.ReadMessage()
		if e != nil {
			errors <- e
			return
		}
		if string(raw) != "40" {
			t.Error("missing CONNECT")
		}
		c.WriteMessage(1, []byte(`40{"sid":"test"}`))
		c.WriteMessage(1, []byte("2probe"))
		_, raw, e = c.ReadMessage()
		if e != nil {
			errors <- e
			return
		}
		if string(raw) != "3probe" {
			t.Error("missing pong")
		}
		c.WriteMessage(1, []byte(`42["serverInfo",{"peers_count":1}]`))
		errors <- nil
	}))
	defer s.Close()
	// Dial refuses unknown TLS authorities, including this private test CA.
	if _, e := Dial(context.Background(), s.URL); e == nil {
		t.Fatal("unknown signaling certificate accepted")
	}
	c, e := dial(context.Background(), s.URL, websocket.Dialer{TLSClientConfig: s.Client().Transport.(*http.Transport).TLSClientConfig, HandshakeTimeout: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	select {
	case event := <-c.Events:
		if event.Name != "serverInfo" {
			t.Fatal("wrong event")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("heartbeat/event timeout")
	}
	if e = <-errors; e != nil {
		t.Fatal(e)
	}
}
