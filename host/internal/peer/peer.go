// SPDX-License-Identifier: AGPL-3.0
package peer

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
	"github.com/vroby65/p2pRemote/host/internal/signal"
	"io"
	"log"
	"net/netip"
	"strings"
	"time"
)

const label = "p2premote-poc-v1"

type addPeer struct {
	ID    string `json:"peer_id"`
	Offer bool   `json:"should_create_offer"`
}
type description struct {
	ID  string                    `json:"peer_id"`
	SDP webrtc.SessionDescription `json:"session_description"`
}

func Run(ctx context.Context, cfg Config) error {
	delay := time.Second
	for {
		start := time.Now()
		err := session(ctx, cfg)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Printf("state=reconnecting retry_in=%s cause=%v", delay, err)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if time.Since(start) > 30*time.Second {
			delay = time.Second
		} else {
			delay = min(delay*2, 15*time.Second)
		}
	}
}
func session(ctx context.Context, cfg Config) error {
	sig, err := signal.Dial(ctx, cfg.Signal)
	if err != nil {
		return fmt.Errorf("signaling: %w", err)
	}
	defer sig.Close()
	random := make([]byte, 16)
	if _, err = rand.Read(random); err != nil {
		return err
	}
	if err = sig.Emit("join", map[string]any{"channel": cfg.Room, "channel_password": "", "peer_uuid": hex.EncodeToString(random), "peer_name": "p2pRemote-PoC", "peer_info": map[string]string{"osName": "Go", "browserName": "Pion"}, "peer_video": false, "peer_audio": false, "peer_video_status": false, "peer_audio_status": false, "peer_screen_status": false, "peer_hand_status": false, "peer_rec_status": false, "peer_privacy_status": true}); err != nil {
		return err
	}
	log.Print("state=waiting signaling=connected")
	var pc *webrtc.PeerConnection
	defer func() {
		if pc != nil {
			_ = pc.Close()
		}
	}()
	sessionCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	outcome := make(chan error, 1)
	report := func(err error) {
		select {
		case outcome <- err:
		default:
		}
	}
	authenticated := make(chan struct{}, 1)
	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	timeout := timer.C
	remoteID := ""
	established := false
	isAuthenticated := func() bool {
		if established {
			return true
		}
		select {
		case <-authenticated:
			established = true
			timer.Stop()
			timeout = nil
			return true
		default:
			return false
		}
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout:
			return errors.New("peer/ICE/authentication timeout")
		case <-authenticated:
			established = true
			timer.Stop()
			timeout = nil
		case err := <-outcome:
			return err
		case err := <-sig.Errors:
			if isAuthenticated() {
				log.Print("state=signaling-lost datachannel=retained")
				continue
			}
			return fmt.Errorf("signaling lost: %w", err)
		case event := <-sig.Events:
			switch event.Name {
			case "unauthorized", "roomIsLocked", "redirect":
				return fmt.Errorf("MiroTalk denied join: %s", event.Name)
			case "addPeer":
				var info addPeer
				if err = json.Unmarshal(event.Data, &info); err != nil {
					return err
				}
				if pc != nil {
					continue
				} // exactly one connection, bounded resource use
				remoteID = info.ID
				var setting webrtc.SettingEngine
				setting.DetachDataChannels()
				setting.EnableDataChannelBlockWrite(true)
				if cfg.IPv4 {
					setting.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
				}
				setting.SetICETimeouts(5*time.Second, 20*time.Second, 2*time.Second)
				api := webrtc.NewAPI(webrtc.WithSettingEngine(setting))
				pc, err = api.NewPeerConnection(cfg.ICE)
				if err != nil {
					return err
				}
				pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
					log.Printf("state=webrtc-%s", state)
					if state == webrtc.PeerConnectionStateFailed {
						report(errors.New("WebRTC failed"))
					}
				})
				bind := func(dc *webrtc.DataChannel) {
					if dc.Label() != label {
						_ = dc.Close()
						return
					}
					dc.OnOpen(func() {
						raw, err := dc.DetachWithDeadline()
						if err != nil {
							report(err)
							return
						}
						go func() {
							report(exchange(sessionCtx, &stream{ReadWriteCloserDeadliner: raw, channel: dc}, cfg, info.Offer, pc, authenticated))
						}()
					})
				}
				if info.Offer {
					dc, e := pc.CreateDataChannel(label, nil)
					if e != nil {
						return e
					}
					bind(dc)
					if err = sendDescription(sessionCtx, sig, pc, remoteID, true); err != nil {
						return err
					}
				} else {
					pc.OnDataChannel(bind)
				}
			case "sessionDescription":
				var msg description
				if err = json.Unmarshal(event.Data, &msg); err != nil {
					return err
				}
				if pc == nil || msg.ID != remoteID {
					continue
				}
				if err = pc.SetRemoteDescription(msg.SDP); err != nil {
					return err
				}
				if msg.SDP.Type == webrtc.SDPTypeOffer {
					if err = sendDescription(sessionCtx, sig, pc, remoteID, false); err != nil {
						return err
					}
				}
			case "removePeer":
				var msg addPeer
				if err = json.Unmarshal(event.Data, &msg); err != nil {
					return err
				}
				if msg.ID == remoteID {
					if isAuthenticated() {
						continue
					}
					return errors.New("peer left")
				}
			}
		}
	}
}

// Non-trickle ICE includes all gathered candidates in relaySDP. This avoids an
// early-candidate queue and works with MiroTalk's unmodified relaySDP event.
func sendDescription(ctx context.Context, sig *signal.Client, pc *webrtc.PeerConnection, id string, offer bool) error {
	var desc webrtc.SessionDescription
	var err error
	if offer {
		desc, err = pc.CreateOffer(nil)
	} else {
		desc, err = pc.CreateAnswer(nil)
	}
	if err != nil {
		return err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err = pc.SetLocalDescription(desc); err != nil {
		return err
	}
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errors.New("ICE gathering timeout")
	case <-gathered:
	}
	return sig.Emit("relaySDP", map[string]any{"peer_id": id, "session_description": pc.LocalDescription()})
}
func mode(pair *webrtc.ICECandidatePair) string {
	if pair.Local.Typ == webrtc.ICECandidateTypeRelay || pair.Remote.Typ == webrtc.ICECandidateTypeRelay {
		return "TURN relay"
	}
	l, le := netip.ParseAddr(pair.Local.Address)
	r, re := netip.ParseAddr(pair.Remote.Address)
	if pair.Local.Typ == webrtc.ICECandidateTypeHost && pair.Remote.Typ == webrtc.ICECandidateTypeHost && le == nil && re == nil && (l.IsPrivate() || l.IsLoopback()) && (r.IsPrivate() || r.IsLoopback()) {
		return "LAN"
	}
	return "P2P direct"
}
func verifyPath(pair *webrtc.ICECandidatePair, cfg Config) error {
	if pair == nil || pair.Local == nil || pair.Remote == nil {
		return errors.New("no selected ICE pair")
	}
	if (cfg.RequireDirect || cfg.RequireWAN) && mode(pair) == "TURN relay" {
		return errors.New("direct verification rejected relay")
	}
	if cfg.RequireWAN {
		l, le := publicLocal(pair, cfg.mappings)
		r, re := netip.ParseAddr(pair.Remote.Address)
		if le != nil || re != nil || !l.IsGlobalUnicast() || !r.IsGlobalUnicast() || l.IsPrivate() || r.IsPrivate() || l == r {
			return errors.New("WAN verification needs a public local/STUN mapping and a distinct selected remote public address")
		}
	}
	return nil
}

type message struct {
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
}

func exchange(ctx context.Context, raw *stream, cfg Config, server bool, pc *webrtc.PeerConnection, authenticated chan<- struct{}) error {
	defer raw.Close()
	closeOnCancel := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer closeOnCancel()
	var conn *tls.Conn
	if server {
		conn = tls.Server(raw, cfg.TLS.Clone())
	} else {
		conn = tls.Client(raw, cfg.TLS.Clone())
	}
	if err := conn.SetDeadline(time.Now().Add(12 * time.Second)); err != nil {
		return err
	}
	if err := conn.HandshakeContext(ctx); err != nil {
		return fmt.Errorf("mutual authentication: %w", err)
	}
	authenticated <- struct{}{}
	transport := pc.SCTP().Transport().ICETransport()
	pair, err := transport.GetSelectedCandidatePair()
	if err != nil {
		return err
	}
	cfg.mappings = gatheredMappings(pc.LocalDescription())
	if err = verifyPath(pair, cfg); err != nil {
		log.Printf("event=path_rejected local=%s/%s remote=%s/%s reason=%v", pair.Local.Address, pair.Local.Typ, pair.Remote.Address, pair.Remote.Typ, err)
		return err
	}
	logPath := func(pair *webrtc.ICECandidatePair) {
		public, _ := publicLocal(pair, cfg.mappings)
		raw, _ := json.Marshal(map[string]any{"local_public_address": public.String(), "event": "authenticated_path", "mode": mode(pair), "local_type": pair.Local.Typ.String(), "remote_type": pair.Remote.Typ.String(), "local_address": pair.Local.Address, "remote_address": pair.Remote.Address, "local_port": pair.Local.Port, "remote_port": pair.Remote.Port, "protocol": pair.Local.Protocol.String(), "mutual_tls": true})
		log.Print(string(raw))
	}
	logPath(pair)
	transport.OnSelectedCandidatePairChange(func(pair *webrtc.ICECandidatePair) {
		if verifyPath(pair, cfg) != nil {
			_ = raw.Close()
			return
		}
		logPath(pair)
	})
	// One reader preserves ordering between complete frames and a later EOF.
	type received struct {
		msg message
		err error
	}
	incoming := make(chan received, 8)
	go func() {
		for {
			var m message
			_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			err := readMessage(conn, &m)
			if err == nil && len(m.Text) > 4096 {
				err = errors.New("message too large")
			}
			select {
			case incoming <- received{m, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	send := func(m message) error {
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return writeMessage(conn, m)
	}
	if cfg.Send {
		if err = send(message{"data", cfg.Message}); err != nil {
			return err
		}
	}
	awaitingClose := false
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err = send(message{Kind: "ping"}); err != nil {
				return err
			}
		case event := <-incoming:
			if event.err != nil {
				if awaitingClose && errors.Is(event.err, io.EOF) {
					log.Print("event=proof_complete")
					return nil
				}
				if errors.Is(event.err, io.EOF) {
					return errors.New("authenticated peer disconnected")
				}
				return event.err
			}
			m := event.msg
			switch m.Kind {
			case "ping":
				err = send(message{Kind: "pong"})
			case "pong":
			case "data":
				if cfg.Send {
					return errors.New("unexpected data at sender")
				}
				log.Printf("event=data_received bytes=%d", len(m.Text))
				err = send(message{"echo", m.Text})
			case "echo":
				if !cfg.Send || m.Text != cfg.Message {
					return errors.New("echo mismatch")
				}
				log.Printf("event=echo_verified bytes=%d", len(m.Text))
				if cfg.Once {
					if err = send(message{Kind: "done"}); err != nil {
						return err
					}
				}
			case "done":
				if cfg.Send {
					return errors.New("unexpected done")
				}
				err = send(message{Kind: "complete"})
			case "complete":
				if !cfg.Send || !cfg.Once {
					return errors.New("unexpected completion")
				}
				if err = send(message{Kind: "receipt"}); err != nil {
					return err
				}
				awaitingClose = true
			case "receipt":
				if cfg.Send {
					return errors.New("unexpected receipt")
				}
				// Receipt proves that our final application record arrived. TLS close_notify
				// lets the sender distinguish clean completion from a transport failure.
				_ = conn.CloseWrite()
				_ = raw.drain(ctx) // cleanup after application delivery was acknowledged
				log.Print("event=proof_complete")
				if cfg.Once {
					return nil
				}
				return errors.New("peer completed one-shot proof")

			default:
				return errors.New("unknown application message")
			}
			if err != nil {
				return err
			}
		}
	}
}

// Length-prefixed application frames bound allocation before JSON decoding.
func readMessage(r io.Reader, m *message) error {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(header[:])
	if size == 0 || size > 8192 {
		return errors.New("invalid frame size")
	}
	raw := make([]byte, size)
	if _, err := io.ReadFull(r, raw); err != nil {
		return err
	}
	return json.Unmarshal(raw, m)
}
func writeMessage(w io.Writer, m message) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(raw) > 8192 {
		return errors.New("frame too large")
	}
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(raw)))
	if _, err = w.Write(header[:]); err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

// NAT candidates retain the host socket as their base. ICE may nominate that
// private host candidate even when its peer sees a public STUN mapping.
type natMapping struct {
	Public, Base string
	BasePort     uint16
}

func publicLocal(pair *webrtc.ICECandidatePair, mappings []natMapping) (netip.Addr, error) {
	l, err := netip.ParseAddr(pair.Local.Address)
	if err == nil && l.IsGlobalUnicast() && !l.IsPrivate() {
		return l, nil
	}
	for _, m := range mappings {
		if m.Base == pair.Local.Address && m.BasePort == pair.Local.Port {
			a, e := netip.ParseAddr(m.Public)
			if e == nil && a.IsGlobalUnicast() && !a.IsPrivate() {
				return a, nil
			}
		}
	}
	return netip.Addr{}, errors.New("no public mapping for selected local socket")
}
func gatheredMappings(desc *webrtc.SessionDescription) []natMapping {
	if desc == nil {
		return nil
	}
	var mappings []natMapping
	for _, line := range strings.Split(desc.SDP, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "a=candidate:") {
			continue
		}
		c, err := ice.UnmarshalCandidate(strings.TrimPrefix(line, "a="))
		if err != nil || c.Type() != ice.CandidateTypeServerReflexive {
			continue
		}
		base := c.RelatedAddress()
		if base == nil {
			continue
		}
		mappings = append(mappings, natMapping{c.Address(), base.Address, uint16(base.Port)})
	}
	return mappings
}
