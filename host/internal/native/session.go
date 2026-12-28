// SPDX-License-Identifier: AGPL-3.0
// Package native adapts TailRemote's encoded frames and callbacks to Pion.
// Authentication is enforced by the browser gateway before native API requests.
package native

import (
	"context"
	"encoding/binary"
	"errors"
	"github.com/pion/interceptor"
	"github.com/pion/interceptor/pkg/cc"
	"github.com/pion/interceptor/pkg/gcc"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	ICE                                      webrtc.Configuration
	Connected, Disconnected, RequestKeyframe func()
	TargetBitrate                            func(uint32)
	DataOpen                                 func(string)
	DataMessage                              func([]byte)
	MinBitrate, MaxBitrate                   uint32
	MTU                                      uint16
}
type Stats struct {
	Connected, DataReady, AudioEnabled                                          bool
	Codec, Fmtp                                                                 string
	VideoPT, AudioPT                                                            uint8
	Frames, Keyframes, Packets, Bytes, AudioPackets, AudioBytes, PLI, FIR, NACK uint64
	TargetBitrate                                                               uint32
}
type Frame struct {
	Data, VPS, SPS, PPS []byte
	AVCC, Keyframe      bool
	Timestamp           uint32
}
type Session struct {
	videoMu            sync.Mutex
	audioMu            sync.Mutex
	cfg                Config
	mu                 sync.Mutex
	callbackMu         sync.RWMutex
	closed             bool
	pc                 *webrtc.PeerConnection
	video, audio       *webrtc.TrackLocalStaticRTP
	input              *webrtc.DataChannel
	preferred          string
	stats              Stats
	videoSeq, audioSeq uint16
	payloader          rtp.Payloader
}

func New(cfg Config) *Session {
	if cfg.MTU == 0 {
		cfg.MTU = 1200
	}
	if cfg.MaxBitrate == 0 {
		cfg.MaxBitrate = 20_000_000
	}
	if cfg.MinBitrate == 0 {
		cfg.MinBitrate = 300_000
	}
	return &Session{cfg: cfg, preferred: "H264", stats: Stats{TargetBitrate: cfg.MaxBitrate}}
}
func (s *Session) callback(f func()) {
	if f == nil {
		return
	}
	s.callbackMu.RLock()
	defer s.callbackMu.RUnlock()
	if !s.closed {
		f()
	}
}
func (s *Session) Close() {
	s.callbackMu.Lock()
	s.closed = true
	s.callbackMu.Unlock()
	s.mu.Lock()
	pc := s.pc
	s.pc = nil
	s.mu.Unlock()
	if pc != nil {
		_ = pc.Close()
	}
}
func (s *Session) SetPreferredCodec(codec string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.EqualFold(codec, "H265") || strings.EqualFold(codec, "HEVC") {
		s.preferred = "H265"
	} else {
		s.preferred = "H264"
	}
}
func (s *Session) SetBitrate(minimum, maximum uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if minimum > 0 {
		s.cfg.MinBitrate = minimum
	}
	if maximum > 0 {
		s.cfg.MaxBitrate = maximum
	}
	s.stats.TargetBitrate = min(s.stats.TargetBitrate, s.cfg.MaxBitrate)
}
func (s *Session) Stats() Stats { s.mu.Lock(); defer s.mu.Unlock(); return s.stats }
func codecFromOffer(raw, preferred string) (webrtc.RTPCodecParameters, error) {
	type codec struct {
		pt         uint8
		name, fmtp string
	}
	var offered []codec
	fmtps := map[uint8]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "a=rtpmap:") {
			f := strings.Fields(strings.TrimPrefix(line, "a=rtpmap:"))
			if len(f) != 2 {
				continue
			}
			pt, e := strconv.ParseUint(f[0], 10, 8)
			if e != nil {
				continue
			}
			name := strings.Split(f[1], "/")[0]
			offered = append(offered, codec{uint8(pt), strings.ToUpper(name), ""})
		}
		if strings.HasPrefix(line, "a=fmtp:") {
			f := strings.SplitN(strings.TrimPrefix(line, "a=fmtp:"), " ", 2)
			if len(f) == 2 {
				pt, e := strconv.ParseUint(f[0], 10, 8)
				if e == nil {
					fmtps[uint8(pt)] = f[1]
				}
			}
		}
	}
	for _, wanted := range []string{preferred, "H264"} {
		for _, c := range offered {
			if c.name != wanted {
				continue
			}
			fmtp := fmtps[c.pt]
			if wanted == "H264" && !strings.Contains(fmtp, "packetization-mode=1") {
				continue
			}
			return webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: "video/" + wanted, ClockRate: 90000, SDPFmtpLine: fmtp, RTCPFeedback: []webrtc.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}, {Type: "ccm", Parameter: "fir"}, {Type: "goog-remb"}, {Type: "transport-cc"}}}, PayloadType: webrtc.PayloadType(c.pt)}, nil
		}
	}
	return webrtc.RTPCodecParameters{}, errors.New("offer has no supported H264/H265 codec")
}
func (s *Session) HandleOffer(ctx context.Context, raw string) (string, error) {
	s.mu.Lock()
	pc := s.pc
	preferred := s.preferred
	s.mu.Unlock()
	if pc == nil {
		videoCodec, err := codecFromOffer(raw, preferred)
		if err != nil {
			return "", err
		}
		me := &webrtc.MediaEngine{}
		if err = me.RegisterCodec(videoCodec, webrtc.RTPCodecTypeVideo); err != nil {
			return "", err
		}
		if err = me.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: "minptime=10;useinbandfec=1;stereo=1"}, PayloadType: 111}, webrtc.RTPCodecTypeAudio); err != nil {
			return "", err
		}
		ir := &interceptor.Registry{}
		congestion, err := cc.NewInterceptor(func() (cc.BandwidthEstimator, error) {
			return gcc.NewSendSideBWE(gcc.SendSideBWEInitialBitrate(int(s.cfg.MaxBitrate)), gcc.SendSideBWEMinBitrate(int(s.cfg.MinBitrate)), gcc.SendSideBWEMaxBitrate(int(s.cfg.MaxBitrate)))
		})
		if err != nil {
			return "", err
		}
		congestion.OnNewPeerConnection(func(_ string, bwe cc.BandwidthEstimator) {
			bwe.OnTargetBitrateChange(func(rate int) {
				s.mu.Lock()
				rate = min(rate, int(s.cfg.MaxBitrate))
				s.stats.TargetBitrate = uint32(max(rate, int(s.cfg.MinBitrate)))
				value := s.stats.TargetBitrate
				s.mu.Unlock()
				s.callback(func() {
					if s.cfg.TargetBitrate != nil {
						s.cfg.TargetBitrate(value)
					}
				})
			})
		})
		ir.Add(congestion)
		if err = webrtc.ConfigureTWCCHeaderExtensionSender(me, ir); err != nil {
			return "", err
		}
		if err = webrtc.RegisterDefaultInterceptors(me, ir); err != nil {
			return "", err
		}
		var settings webrtc.SettingEngine
		settings.SetSCTPMaxMessageSize(262144)
		settings.SetICETimeouts(5*time.Second, 20*time.Second, 2*time.Second)
		pc, err = webrtc.NewAPI(webrtc.WithMediaEngine(me), webrtc.WithInterceptorRegistry(ir), webrtc.WithSettingEngine(settings)).NewPeerConnection(s.cfg.ICE)
		if err != nil {
			return "", err
		}
		video, err := webrtc.NewTrackLocalStaticRTP(videoCodec.RTPCodecCapability, "video", "p2pRemote")
		if err != nil {
			pc.Close()
			return "", err
		}
		sender, err := pc.AddTrack(video)
		if err != nil {
			pc.Close()
			return "", err
		}
		s.mu.Lock()
		s.pc = pc
		s.video = video
		s.stats.Codec = strings.TrimPrefix(videoCodec.MimeType, "video/")
		s.stats.Fmtp = videoCodec.SDPFmtpLine
		s.stats.VideoPT = uint8(videoCodec.PayloadType)
		if s.stats.Codec == "H265" {
			s.payloader = &codecs.H265Payloader{}
		} else {
			s.payloader = &codecs.H264Payloader{}
		}
		s.mu.Unlock()
		go s.readRTCP(sender)
		pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
			s.mu.Lock()
			s.stats.Connected = state == webrtc.PeerConnectionStateConnected
			s.mu.Unlock()
			if state == webrtc.PeerConnectionStateConnected {
				s.callback(s.cfg.Connected)
			} else if state == webrtc.PeerConnectionStateFailed || state == webrtc.PeerConnectionStateDisconnected {
				s.callback(s.cfg.Disconnected)
			}
		})
		pc.OnDataChannel(func(dc *webrtc.DataChannel) {
			if dc.Label() != "input" && dc.Label() != "mouse" {
				dc.Close()
				return
			}
			dc.OnOpen(func() {
				if dc.Label() == "input" {
					s.mu.Lock()
					s.input = dc
					s.stats.DataReady = true
					s.mu.Unlock()
				}
				s.callback(func() {
					if s.cfg.DataOpen != nil {
						s.cfg.DataOpen(dc.Label())
					}
				})
			})
			dc.OnMessage(func(m webrtc.DataChannelMessage) {
				s.callback(func() {
					if s.cfg.DataMessage != nil {
						s.cfg.DataMessage(m.Data)
					}
				})
			})
		})
	}
	if strings.Contains(raw, "m=audio ") {
		s.mu.Lock()
		hasAudio := s.audio != nil
		s.mu.Unlock()
		if !hasAudio {
			audio, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, "audio", "p2pRemote")
			if err != nil {
				return "", err
			}
			sender, err := pc.AddTrack(audio)
			if err != nil {
				return "", err
			}
			s.mu.Lock()
			s.audio = audio
			s.stats.AudioEnabled = true
			s.stats.AudioPT = 111
			s.mu.Unlock()
			go s.readRTCP(sender)
		}
	}
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: raw}); err != nil {
		return "", err
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return "", err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err = pc.SetLocalDescription(answer); err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-gathered:
		return pc.LocalDescription().SDP, nil
	}
}
func (s *Session) readRTCP(sender *webrtc.RTPSender) {
	for {
		packets, _, err := sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, packet := range packets {
			switch p := packet.(type) {
			case *rtcp.PictureLossIndication:
				s.mu.Lock()
				s.stats.PLI++
				s.mu.Unlock()
				s.callback(s.cfg.RequestKeyframe)
			case *rtcp.FullIntraRequest:
				s.mu.Lock()
				s.stats.FIR++
				s.mu.Unlock()
				s.callback(s.cfg.RequestKeyframe)
			case *rtcp.TransportLayerNack:
				s.mu.Lock()
				s.stats.NACK++
				s.mu.Unlock()
			case *rtcp.ReceiverEstimatedMaximumBitrate:
				s.mu.Lock()
				s.stats.TargetBitrate = min(uint32(p.Bitrate), s.cfg.MaxBitrate)
				value := s.stats.TargetBitrate
				s.mu.Unlock()
				s.callback(func() {
					if s.cfg.TargetBitrate != nil {
						s.cfg.TargetBitrate(value)
					}
				})
			}
		}
	}
}
func annexB(frame Frame) ([]byte, error) {
	if !frame.AVCC {
		return frame.Data, nil
	}
	var result []byte
	remaining := frame.Data
	for len(remaining) > 0 {
		if len(remaining) < 4 {
			return nil, errors.New("truncated AVCC length")
		}
		size := int(binary.BigEndian.Uint32(remaining[:4]))
		remaining = remaining[4:]
		if size <= 0 || size > len(remaining) {
			return nil, errors.New("invalid AVCC NAL length")
		}
		result = append(result, 0, 0, 0, 1)
		result = append(result, remaining[:size]...)
		remaining = remaining[size:]
	}
	return result, nil
}
func (s *Session) SendVideo(frame Frame) (int, error) {
	s.videoMu.Lock()
	defer s.videoMu.Unlock()
	data, err := annexB(frame)
	if err != nil {
		return 0, err
	}
	if frame.Keyframe {
		var headers []byte
		for _, p := range [][]byte{frame.VPS, frame.SPS, frame.PPS} {
			if len(p) > 0 {
				headers = append(headers, 0, 0, 0, 1)
				headers = append(headers, p...)
			}
		}
		if len(headers) > 0 {
			data = append(headers, data...)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.video == nil || s.payloader == nil {
		return 0, errors.New("video transport unavailable")
	}
	payloads := s.payloader.Payload(s.cfg.MTU-32, data)
	for i, payload := range payloads {
		s.videoSeq++
		packet := &rtp.Packet{Header: rtp.Header{Version: 2, SequenceNumber: s.videoSeq, Timestamp: frame.Timestamp, Marker: i == len(payloads)-1}, Payload: payload}
		track := s.video
		s.mu.Unlock()
		err = track.WriteRTP(packet)
		s.mu.Lock()
		if err != nil {
			return i, err
		}
		s.stats.Packets++
		s.stats.Bytes += uint64(len(payload))
	}
	s.stats.Frames++
	if frame.Keyframe {
		s.stats.Keyframes++
	}
	return len(payloads), nil
}
func (s *Session) SendAudio(data []byte, timestamp uint32) error {
	s.audioMu.Lock()
	defer s.audioMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.audio == nil {
		return errors.New("audio transport unavailable")
	}
	s.audioSeq++
	packet := &rtp.Packet{Header: rtp.Header{Version: 2, SequenceNumber: s.audioSeq, Timestamp: timestamp, Marker: true}, Payload: data}
	track := s.audio
	s.mu.Unlock()
	err := track.WriteRTP(packet)
	s.mu.Lock()
	if err == nil {
		s.stats.AudioPackets++
		s.stats.AudioBytes += uint64(len(data))
	}
	return err
}
func (s *Session) SendData(data []byte, binary bool) error {
	s.mu.Lock()
	dc := s.input
	s.mu.Unlock()
	if dc == nil {
		return errors.New("input DataChannel unavailable")
	}
	if dc.BufferedAmount() > 1<<20 {
		return errors.New("input DataChannel backpressure")
	}
	if binary {
		return dc.Send(data)
	}
	return dc.SendText(string(data))
}
