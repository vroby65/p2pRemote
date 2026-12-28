// SPDX-License-Identifier: AGPL-3.0
package browserhost

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pion/datachannel"
	"github.com/pion/webrtc/v4"
	"github.com/vroby65/p2pRemote/host/internal/signal"
	"github.com/vroby65/p2pRemote/host/internal/webauth"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Server struct {
	host   *Host
	mu     sync.Mutex
	active *peer
	seen   map[string]int64
	peers  sync.WaitGroup
}
type peer struct {
	host      *Host
	pc        *webrtc.PeerConnection
	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
	done      chan struct{}
	control   atomic.Bool
	requests  atomic.Int32
	mu        sync.Mutex
	sessions  map[string]bool
	viewerID  string
	onClosed  func()
}
type signalDescription struct {
	Type      string `json:"type"`
	SDP       string `json:"sdp"`
	Assertion string `json:"p2pRemote"`
}

func (h *Host) Run(ctx context.Context) error {
	raw, err := os.ReadFile(filepath.Join(h.Dir, "runtime", "local.key"))
	if err != nil {
		return err
	}
	h.LocalKey = strings.TrimSpace(string(raw))
	if len(h.LocalKey) != 64 {
		return errors.New("native local capability is invalid")
	}
	server := &Server{host: h, seen: map[string]int64{}}
	defer func() {
		server.mu.Lock()
		active := server.active
		server.mu.Unlock()
		if active != nil {
			active.close()
			<-active.done
		}

		server.peers.Wait()
	}()
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = server.signal(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Printf("signaling reconnect: %v", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}
func (s *Server) signal(ctx context.Context) error {
	c, err := signal.Dial(ctx, s.host.Config.Signal)
	if err != nil {
		return err
	}
	defer c.Close()
	if err = c.Emit("join", map[string]any{"channel": s.host.Config.Room, "peer_uuid": webauth.Nonce(), "peer_name": "p2pRemote host", "peer_info": map[string]string{"osName": "Linux", "browserName": "Pion"}, "peer_video": false, "peer_audio": false, "peer_video_status": false, "peer_audio_status": false}); err != nil {
		return err
	}
	log.Print("p2pRemote signaling connected; awaiting an authorized browser")
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-c.Errors:
			return err
		case event := <-c.Events:
			switch event.Name {
			case "unauthorized", "roomIsLocked":
				return fmt.Errorf("MiroTalk denied join: %s", event.Name)
			case "sessionDescription":
				var msg struct {
					PeerID      string            `json:"peer_id"`
					Description signalDescription `json:"session_description"`
				}
				if json.Unmarshal(event.Data, &msg) != nil || msg.Description.Type != "offer" || msg.Description.Assertion == "" {
					continue
				}
				if err = s.offer(ctx, c, msg.PeerID, msg.Description.Assertion); err != nil {
					log.Printf("browser offer refused: %v", err)
				}
			}
		}
	}
}
func (s *Server) offer(ctx context.Context, c *signal.Client, peerID, token string) error {
	id, err := webauth.Sender(token)
	if err != nil {
		return err
	}
	key, err := s.host.Authorized(id)
	if err != nil {
		return err
	}
	self := webauth.KeyID(s.host.Key.Public().(ed25519.PublicKey))
	offer, err := webauth.Verify(token, key, s.host.Config.Room, self, "offer", "", time.Now())
	if err != nil {
		return err
	}
	s.mu.Lock()
	for n, issued := range s.seen {
		if time.Now().Unix()-issued > 120 {
			delete(s.seen, n)
		}
	}
	_, replayed := s.seen[id+offer.Nonce]
	if replayed || len(s.seen) >= 256 {
		s.mu.Unlock()
		return errors.New("replayed offer or replay cache limit")
	}
	s.seen[id+offer.Nonce] = offer.Issued
	old := s.active
	s.mu.Unlock()
	if old != nil {
		old.close()
	}
	var settings webrtc.SettingEngine
	settings.DetachDataChannels()
	settings.EnableDataChannelBlockWrite(true)
	settings.SetICETimeouts(5*time.Second, 20*time.Second, 2*time.Second)
	pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(settings)).NewPeerConnection(s.host.ICE)
	if err != nil {
		return err
	}
	peerCtx, cancel := context.WithCancel(ctx)
	s.peers.Add(1)
	p := &peer{onClosed: s.peers.Done, host: s.host, pc: pc, ctx: peerCtx, cancel: cancel, sessions: map[string]bool{}, viewerID: id, done: make(chan struct{})}
	s.mu.Lock()
	s.active = p
	s.mu.Unlock()
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateClosed {
			p.close()
		}
	})
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		if dc.Label() != "p2p-control" && dc.Label() != "p2p-http" {
			dc.Close()
			return
		}
		if dc.Label() == "p2p-control" && !p.control.CompareAndSwap(false, true) {
			dc.Close()
			return
		}
		if dc.Label() == "p2p-http" && p.requests.Add(1) > 8 {
			p.requests.Add(-1)
			dc.Close()
			return
		}
		dc.OnOpen(func() {
			raw, e := dc.DetachWithDeadline()
			if e != nil {
				dc.Close()
				return
			}
			if dc.Label() == "p2p-control" {
				go p.keepalive(raw)
			} else {
				go func() { defer p.requests.Add(-1); p.serveHTTP(raw) }()
			}
		})
	})
	if err = pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}); err != nil {
		p.close()
		return err
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		p.close()
		return err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err = pc.SetLocalDescription(answer); err != nil {
		p.close()
		return err
	}
	go func() {
		timer := time.NewTimer(20 * time.Second)
		defer timer.Stop()
		select {
		case <-peerCtx.Done():
			return
		case <-timer.C:
			p.close()
			return
		case <-gathered:
		}
		answer := webauth.Envelope{Version: 1, Kind: "answer", Room: s.host.Config.Room, From: self, To: id, Nonce: webauth.Nonce(), Reply: offer.Nonce, Issued: time.Now().Unix(), SDP: pc.LocalDescription().SDP}
		signed, e := webauth.Sign(s.host.Key, answer)
		if e == nil {
			e = c.Emit("relaySDP", map[string]any{"peer_id": peerID, "session_description": signalDescription{Type: "answer", Assertion: signed}})
		}
		if e != nil {
			p.close()
			return
		}
		timer.Reset(30 * time.Second)
		select {
		case <-peerCtx.Done():
			return
		case <-timer.C:
			if pc.ConnectionState() != webrtc.PeerConnectionStateConnected {
				p.close()
			}
		}
	}()
	return nil
}
func (p *peer) close() {
	p.closeOnce.Do(func() {
		p.cancel()
		go func() { defer close(p.done); defer p.onClosed(); _ = p.pc.Close(); p.cleanupSessions() }()
	})
}
func (p *peer) keepalive(raw datachannel.ReadWriteCloserDeadliner) {
	defer raw.Close()
	defer p.close()
	stop := context.AfterFunc(p.ctx, func() { raw.Close() })
	defer stop()
	send := func(value any) error {
		bytes, _ := json.Marshal(value)
		raw.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, e := raw.Write(bytes)
		return e
	}
	if err := send(map[string]any{"kind": "config", "iceServers": p.host.ICE.ICEServers}); err != nil {
		return
	}
	var buffer [16384]byte
	for {
		raw.SetReadDeadline(time.Now().Add(15 * time.Second))
		n, err := raw.Read(buffer[:])
		if err != nil {
			return
		}
		var msg struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal(buffer[:n], &msg) != nil || msg.Kind != "ping" {
			return
		}
		if _, err = p.host.Authorized(p.viewerID); err != nil {
			return
		}
		mode := "P2P direct"
		pair, _ := p.pc.SCTP().Transport().ICETransport().GetSelectedCandidatePair()
		if pair != nil {
			if pair.Local.Typ == webrtc.ICECandidateTypeRelay || pair.Remote.Typ == webrtc.ICECandidateTypeRelay {
				mode = "TURN relay"
			} else if (net.ParseIP(pair.Local.Address).IsPrivate() || net.ParseIP(pair.Local.Address).IsLoopback()) && (net.ParseIP(pair.Remote.Address).IsPrivate() || net.ParseIP(pair.Remote.Address).IsLoopback()) {
				mode = "LAN"
			}
		}
		if err = send(map[string]any{"kind": "pong", "mode": mode}); err != nil {
			return
		}
	}
}
