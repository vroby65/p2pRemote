// SPDX-License-Identifier: AGPL-3.0
// Pion implementation of the native host's TailRTC ABI. Build as c-shared.
package main

/*
#include "bridge.h"
#include <stdlib.h>
#include <string.h>
*/
import "C"
import (
	"context"
	"github.com/pion/webrtc/v4"
	"github.com/vroby65/p2pRemote/host/internal/browserhost"
	"github.com/vroby65/p2pRemote/host/internal/native"
	"log"
	"os"
	"path/filepath"
	"runtime/cgo"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// Set by the authenticated browser gateway before native media sessions start.
var mediaICE webrtc.Configuration
var mediaMu sync.RWMutex
var gatewayCancel context.CancelFunc
var gatewayDone chan struct{}

func session(id C.uintptr_t) *native.Session { return cgo.Handle(id).Value().(*native.Session) }

//export p2p_create
func p2p_create(config unsafe.Pointer) C.uintptr_t {
	c := (*C.tailrtc_config_t)(config)
	mediaMu.RLock()
	iceConfig := mediaICE
	mediaMu.RUnlock()
	s := native.New(native.Config{ICE: iceConfig, MTU: uint16(c.mtu), MinBitrate: uint32(c.min_bitrate_bps), MaxBitrate: uint32(c.max_bitrate_bps),
		Connected: func() { C.p2p_cb_connected(c) }, Disconnected: func() { C.p2p_cb_disconnected(c) }, RequestKeyframe: func() { C.p2p_cb_keyframe(c) },
		TargetBitrate: func(rate uint32) { C.p2p_cb_bitrate(c, C.uint32_t(rate)) },
		DataOpen:      func(label string) { raw := C.CString(label); defer C.free(unsafe.Pointer(raw)); C.p2p_cb_open(c, raw) },
		DataMessage: func(data []byte) {
			if len(data) > 0 {
				C.p2p_cb_message(c, (*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)))
			}
		}})
	return C.uintptr_t(cgo.NewHandle(s))
}

//export p2p_destroy
func p2p_destroy(id C.uintptr_t) { session(id).Close(); cgo.Handle(id).Delete() }

//export p2p_codec
func p2p_codec(id C.uintptr_t, codec *C.char) {
	if codec != nil {
		session(id).SetPreferredCodec(C.GoString(codec))
	}
}

//export p2p_bitrate
func p2p_bitrate(id C.uintptr_t, minimum, maximum C.uint32_t) {
	session(id).SetBitrate(uint32(minimum), uint32(maximum))
}

//export p2p_offer
func p2p_offer(id C.uintptr_t, offer, answer *C.char, capacity C.size_t) C.int {
	if offer == nil || answer == nil || capacity < 2 {
		return -1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, err := session(id).HandleOffer(ctx, C.GoString(offer))
	if err != nil {
		log.Printf("native SDP: %v", err)
		return -1
	}
	if len(raw)+1 > int(capacity) {
		return -1
	}
	out := unsafe.Slice((*byte)(unsafe.Pointer(answer)), int(capacity))
	copy(out, raw)
	out[len(raw)] = 0
	return 0
}

//export p2p_data
func p2p_data(id C.uintptr_t, data unsafe.Pointer, length C.size_t, binary C.int) C.int {
	if length > 262144 {
		return -1
	}
	if err := session(id).SendData(C.GoBytes(data, C.int(length)), binary != 0); err != nil {
		return -1
	}
	return 0
}

//export p2p_audio
func p2p_audio(id C.uintptr_t, data unsafe.Pointer, length C.size_t, timestamp C.uint32_t) C.int {
	if length > 1200 {
		return -1
	}
	if err := session(id).SendAudio(C.GoBytes(data, C.int(length)), uint32(timestamp)); err != nil {
		return -1
	}
	return 0
}

//export p2p_video
func p2p_video(id C.uintptr_t, frame unsafe.Pointer) C.int {
	f := (*C.tailrtc_video_frame_t)(frame)
	if f.len > 16<<20 {
		return -1
	}
	copyBytes := func(p *C.uint8_t, n C.size_t) []byte {
		if p == nil || n == 0 || n > 16<<20 {
			return nil
		}
		return C.GoBytes(unsafe.Pointer(p), C.int(n))
	}
	n, err := session(id).SendVideo(native.Frame{Data: copyBytes(f.data, f.len), VPS: copyBytes(f.vps, f.vps_len), SPS: copyBytes(f.sps, f.sps_len), PPS: copyBytes(f.pps, f.pps_len), AVCC: f.is_avcc != 0, Keyframe: f.is_keyframe != 0, Timestamp: uint32(f.rtp_timestamp_90khz)})
	if err != nil {
		return -1
	}
	return C.int(n)
}
func cbool(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

//export p2p_stats
func p2p_stats(id C.uintptr_t, out unsafe.Pointer) {
	value := session(id).Stats()
	s := (*C.tailrtc_stats_t)(out)
	s.connected = cbool(value.Connected)
	s.ice_connected = s.connected
	s.dtls_connected = s.connected
	s.sctp_connected = cbool(value.DataReady)
	s.datachannel_open = s.sctp_connected
	s.audio_enabled = cbool(value.AudioEnabled)
	s.audio_stereo = s.audio_enabled
	if value.Codec == "H265" {
		s.negotiated_codec = C.TAILRTC_CODEC_H265
	} else {
		s.negotiated_codec = C.TAILRTC_CODEC_H264
	}
	s.negotiated_video_pt = C.uint8_t(value.VideoPT)
	s.negotiated_audio_pt = C.uint8_t(value.AudioPT)
	s.packets_sent = C.uint64_t(value.Packets)
	s.bytes_sent = C.uint64_t(value.Bytes)
	s.frames_sent = C.uint64_t(value.Frames)
	s.keyframes_sent = C.uint64_t(value.Keyframes)
	s.pli_count = C.uint64_t(value.PLI)
	s.fir_count = C.uint64_t(value.FIR)
	s.nack_count = C.uint64_t(value.NACK)
	s.audio_packets_sent = C.uint64_t(value.AudioPackets)
	s.audio_bytes_sent = C.uint64_t(value.AudioBytes)
	s.target_bitrate_bps = C.uint32_t(value.TargetBitrate)
	s.available_outgoing_bitrate_bps = s.target_bitrate_bps
	setString := func(out []C.char, value string) {
		raw := unsafe.Slice((*byte)(unsafe.Pointer(&out[0])), len(out))
		clear(raw)
		copy(raw[:len(raw)-1], value)
	}
	setString(s.negotiated_fmtp[:], value.Fmtp)
	for _, field := range strings.Split(value.Fmtp, ";") {
		pair := strings.SplitN(strings.TrimSpace(field), "=", 2)
		if len(pair) == 2 && pair[0] == "profile-level-id" {
			setString(s.negotiated_profile_level_id[:], pair[1])
		}
		if len(pair) == 2 && pair[0] == "profile-id" {
			if pair[1] == "2" {
				s.negotiated_h265_profile_id = 2
			} else {
				s.negotiated_h265_profile_id = 1
			}
		}
	}
}

//export p2p_start
func p2p_start() C.int {
	dir := os.Getenv("P2PREMOTE_CONFIG_DIR")
	if dir == "" {
		log.Print("Use the p2pRemote launcher: configuration directory is required")
		return -1
	}
	h, err := browserhost.Load(filepath.Clean(dir))
	if err != nil {
		log.Printf("p2pRemote configuration: %v", err)
		return -1
	}
	mediaMu.Lock()
	mediaICE = h.ICE
	mediaMu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	gatewayCancel = cancel
	gatewayDone = make(chan struct{})
	go func() {
		defer close(gatewayDone)
		if err := h.Run(ctx); err != nil && ctx.Err() == nil {
			log.Printf("p2pRemote gateway: %v", err)
			os.Exit(1)
		}
	}()
	return 0
}

//export p2p_stop
func p2p_stop() {
	if gatewayCancel != nil {
		gatewayCancel()
		<-gatewayDone
	}
}
func main() {}
