// SPDX-License-Identifier: AGPL-3.0
package peer

import (
	"context"
	"errors"
	"github.com/pion/datachannel"
	"github.com/pion/webrtc/v4"
	"net"
	"time"
)

// stream retains message remainders so TLS sees a byte stream. Each SCTP write
// is at most 16 KiB, comfortably below the negotiated DataChannel limit.
type stream struct {
	datachannel.ReadWriteCloserDeadliner
	pending []byte
	channel *webrtc.DataChannel
	packet  [65536]byte
}

func (s *stream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(s.pending) == 0 {
		n, e := s.ReadWriteCloserDeadliner.Read(s.packet[:])
		if e != nil {
			return 0, e
		}
		s.pending = s.packet[:n]
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}
func (s *stream) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		size := min(len(p), 16384)
		n, e := s.ReadWriteCloserDeadliner.Write(p[:size])
		total += n
		if e != nil {
			return total, e
		}
		p = p[n:]
		if n == 0 {
			return total, net.ErrClosed
		}
	}
	return total, nil
}
func (s *stream) LocalAddr() net.Addr  { return channelAddr("local") }
func (s *stream) RemoteAddr() net.Addr { return channelAddr("remote") }
func (s *stream) SetDeadline(t time.Time) error {
	if e := s.SetReadDeadline(t); e != nil {
		return e
	}
	return s.SetWriteDeadline(t)
}

type channelAddr string

func (a channelAddr) Network() string { return "webrtc" }
func (a channelAddr) String() string  { return string(a) }

// Wait for reliable SCTP acknowledgement before closing the whole PeerConnection.
func (s *stream) drain(ctx context.Context) error {
	if s.channel == nil {
		return errors.New("missing DataChannel for drain")
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for s.channel.BufferedAmount() != 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return errors.New("SCTP drain timeout")
		case <-ticker.C:
		}
	}
	return nil
}
