// SPDX-License-Identifier: AGPL-3.0
package native

import (
	"context"
	"github.com/pion/webrtc/v4"
	"testing"
	"time"
)

func TestPionMediaAndInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	connected := make(chan struct{}, 1)
	messages := make(chan string, 1)
	s := New(Config{Connected: func() { connected <- struct{}{} }, DataMessage: func(data []byte) { messages <- string(data) }})
	defer s.Close()
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if _, err = pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		t.Fatal(err)
	}
	dc, err := pc.CreateDataChannel("input", nil)
	if err != nil {
		t.Fatal(err)
	}
	open := make(chan struct{})
	dc.OnOpen(func() { close(open) })
	received := make(chan byte, 1)
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		p, _, e := track.ReadRTP()
		if e == nil && len(p.Payload) > 0 {
			received <- p.Payload[0]
		}
	})
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	g := webrtc.GatheringCompletePromise(pc)
	if err = pc.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-g:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	answer, err := s.HandleOffer(ctx, pc.LocalDescription().SDP)
	if err != nil {
		t.Fatal(err)
	}
	if s.Stats().Codec != "H264" || s.Stats().VideoPT == 0 {
		t.Fatal("codec negotiation missing")
	}
	if err = pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-connected:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-open:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err = dc.SendText("input packet"); err != nil {
		t.Fatal(err)
	}
	select {
	case value := <-messages:
		if value != "input packet" {
			t.Fatal(value)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err = s.SendVideo(Frame{Data: []byte{0, 0, 0, 1, 0x65, 0x88, 0x84}, Timestamp: 9000, Keyframe: true}); err != nil {
		t.Fatal(err)
	}
	select {
	case value := <-received:
		if value != 0x65 {
			t.Fatal(value)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if s.Stats().Frames != 1 {
		t.Fatal("frame statistics missing")
	}
}
func TestAVCCBounds(t *testing.T) {
	frame := Frame{AVCC: true, Data: []byte{0, 0, 0, 2, 0x65, 0x88}}
	data, err := annexB(frame)
	if err != nil || len(data) != 6 || data[3] != 1 {
		t.Fatal(data, err)
	}
	frame.Data = []byte{0, 0, 0, 3, 0x65}
	if _, err = annexB(frame); err == nil {
		t.Fatal("truncated AVCC accepted")
	}
}
