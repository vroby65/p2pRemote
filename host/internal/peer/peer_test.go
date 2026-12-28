// SPDX-License-Identifier: AGPL-3.0
package peer

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"github.com/pion/webrtc/v4"
	"github.com/vroby65/p2pRemote/host/internal/identity"

	"path/filepath"
	"testing"
	"time"
)

func candidate(addr string, typ webrtc.ICECandidateType) *webrtc.ICECandidate {
	return &webrtc.ICECandidate{Address: addr, Typ: typ}
}
func TestPathRequirements(t *testing.T) {
	for _, tc := range []struct {
		name, l, r string
		lt, rt     webrtc.ICECandidateType
		mode       string
		wan        bool
	}{
		{"LAN", "192.168.1.1", "192.168.1.2", webrtc.ICECandidateTypeHost, webrtc.ICECandidateTypeHost, "LAN", false},
		{"WAN", "8.8.8.8", "1.1.1.1", webrtc.ICECandidateTypeSrflx, webrtc.ICECandidateTypePrflx, "P2P direct", true},
		{"hairpin", "8.8.8.8", "8.8.8.8", webrtc.ICECandidateTypeSrflx, webrtc.ICECandidateTypeSrflx, "P2P direct", false},
		{"relay", "8.8.8.8", "1.1.1.1", webrtc.ICECandidateTypeRelay, webrtc.ICECandidateTypeHost, "TURN relay", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &webrtc.ICECandidatePair{Local: candidate(tc.l, tc.lt), Remote: candidate(tc.r, tc.rt)}
			if mode(p) != tc.mode {
				t.Fatal(mode(p))
			}
			err := verifyPath(p, Config{RequireWAN: true, RequireDirect: true})
			if (err == nil) != tc.wan {
				t.Fatal(err)
			}
			err = verifyPath(p, Config{RequireDirect: true})
			if (err != nil) != (tc.mode == "TURN relay") {
				t.Fatal(err)
			}
		})
	}
}
func TestFrameBoundaries(t *testing.T) {
	var b bytes.Buffer
	in := message{"data", "hello"}
	if e := writeMessage(&b, in); e != nil {
		t.Fatal(e)
	}
	var out message
	if e := readMessage(&b, &out); e != nil || in != out {
		t.Fatal(out, e)
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], 8193)
	if readMessage(bytes.NewReader(header[:]), &out) == nil {
		t.Fatal("oversized frame accepted")
	}
}
func testIdentity(t *testing.T) (string, string) {
	t.Helper()
	d := t.TempDir()
	c, k := filepath.Join(d, "id.pem"), filepath.Join(d, "id.key")
	if e := identity.Generate(c, k); e != nil {
		t.Fatal(e)
	}
	return c, k
}

// Two real Pion peers exercise SCTP, detached stream fragmentation, mutual TLS,
// framing and the entire echo/completion exchange without external services.
func TestPionAuthenticatedEcho(t *testing.T) {
	ac, ak := testIdentity(t)
	bc, bk := testIdentity(t)
	aTLS, e := identity.Config(ac, ak, bc)
	if e != nil {
		t.Fatal(e)
	}
	bTLS, e := identity.Config(bc, bk, ac)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	newPC := func() *webrtc.PeerConnection {
		var s webrtc.SettingEngine
		s.DetachDataChannels()
		s.EnableDataChannelBlockWrite(true)
		p, e := webrtc.NewAPI(webrtc.WithSettingEngine(s)).NewPeerConnection(webrtc.Configuration{})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { p.Close() })
		return p
	}
	a, b := newPC(), newPC()
	results := make(chan error, 2)
	bind := func(p *webrtc.PeerConnection, dc *webrtc.DataChannel, config *tls.Config, send bool) {
		dc.OnOpen(func() {
			r, e := dc.DetachWithDeadline()
			if e != nil {
				results <- e
				return
			}
			go func() {
				results <- exchange(ctx, &stream{ReadWriteCloserDeadliner: r, channel: dc}, Config{TLS: config, Send: send, Once: true, Message: "authenticated test", RequireDirect: true}, send, p, make(chan struct{}, 1))
			}()
		})
	}
	b.OnDataChannel(func(dc *webrtc.DataChannel) { bind(b, dc, bTLS, false) })
	dc, e := a.CreateDataChannel(label, nil)
	if e != nil {
		t.Fatal(e)
	}
	bind(a, dc, aTLS, true)
	offer, e := a.CreateOffer(nil)
	if e != nil {
		t.Fatal(e)
	}
	ga := webrtc.GatheringCompletePromise(a)
	if e = a.SetLocalDescription(offer); e != nil {
		t.Fatal(e)
	}
	select {
	case <-ga:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if e = b.SetRemoteDescription(*a.LocalDescription()); e != nil {
		t.Fatal(e)
	}
	answer, e := b.CreateAnswer(nil)
	if e != nil {
		t.Fatal(e)
	}
	gb := webrtc.GatheringCompletePromise(b)
	if e = b.SetLocalDescription(answer); e != nil {
		t.Fatal(e)
	}
	select {
	case <-gb:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if e = a.SetRemoteDescription(*b.LocalDescription()); e != nil {
		t.Fatal(e)
	}
	for range 2 {
		select {
		case e := <-results:
			if e != nil {
				t.Fatal(e)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestWANWithPrivateSelectedBase(t *testing.T) {
	p := &webrtc.ICECandidatePair{Local: candidate("192.168.1.2", webrtc.ICECandidateTypeHost), Remote: candidate("1.1.1.1", webrtc.ICECandidateTypeSrflx)}
	p.Local.Port = 5000
	desc := &webrtc.SessionDescription{SDP: "v=0\r\na=candidate:1 1 udp 1694498815 8.8.8.8 6000 typ srflx raddr 192.168.1.2 rport 5000\r\n"}
	cfg := Config{RequireWAN: true, mappings: gatheredMappings(desc)}
	if err := verifyPath(p, cfg); err != nil {
		t.Fatal(err)
	}
	cfg.mappings[0].BasePort = 5001
	if verifyPath(p, cfg) == nil {
		t.Fatal("mapping from a different host socket accepted")
	}
	cfg.mappings[0].BasePort = 5000
	cfg.mappings[0].Public = "1.1.1.1"
	if verifyPath(p, cfg) == nil {
		t.Fatal("same public address accepted as WAN")
	}
}
