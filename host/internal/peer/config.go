// SPDX-License-Identifier: AGPL-3.0
package peer

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"github.com/pion/webrtc/v4"
	"github.com/vroby65/p2pRemote/host/internal/identity"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type Config struct {
	mappings                                    []natMapping
	Signal, Room, Message                       string
	TLS                                         *tls.Config
	ICE                                         webrtc.Configuration
	Send, Once, RequireDirect, RequireWAN, IPv4 bool
	Duration                                    time.Duration
}

func Main(send bool) {
	cfg := Config{Send: send}
	var cert, key, authorized, stun, policy string
	flag.StringVar(&cfg.Signal, "signal", "", "MiroTalk HTTPS origin (required)")
	flag.StringVar(&cfg.Room, "room", "", "dedicated test room (required; not a secret)")
	flag.StringVar(&cert, "cert", "identity.pem", "own public certificate")
	flag.StringVar(&key, "key", "identity.key", "own private key")
	flag.StringVar(&authorized, "peer-cert", "", "authorized peer certificate from a trusted exchange (required)")
	flag.StringVar(&stun, "stun", "stun:stun.l.google.com:19302", "STUN URL; empty disables STUN")
	flag.StringVar(&policy, "ice-policy", "all", "all or relay (relay requires explicit TURN credentials)")
	flag.StringVar(&cfg.Message, "message", "hello from p2pRemote", "text to send and verify as an echo")
	flag.BoolVar(&cfg.Once, "once", false, "exit successfully after one authenticated echo exchange")
	flag.BoolVar(&cfg.RequireDirect, "require-direct", false, "reject any selected TURN relay candidate")
	flag.BoolVar(&cfg.RequireWAN, "require-wan", false, "require distinct STUN/public local and selected remote public addresses; implies require-direct")
	flag.DurationVar(&cfg.Duration, "duration", 10*time.Minute, "total runtime, including reconnects")
	flag.BoolVar(&cfg.IPv4, "ipv4", false, "use IPv4 UDP ICE candidates only (for NAT traversal validation)")
	flag.Parse()
	if cfg.Signal == "" || cfg.Room == "" || authorized == "" {
		log.Fatal("-signal, -room and -peer-cert are required")
	}
	if len(cfg.Room) > 128 || strings.ContainsAny(cfg.Room, "/\\?#") || len(cfg.Message) > 4096 || cfg.Duration <= 0 {
		log.Fatal("invalid room, message or duration")
	}
	cfg.RequireDirect = cfg.RequireDirect || cfg.RequireWAN
	var err error
	cfg.TLS, err = identity.Config(cert, key, authorized)
	if err != nil {
		log.Fatal(err)
	}
	if stun != "" {
		cfg.ICE.ICEServers = append(cfg.ICE.ICEServers, webrtc.ICEServer{URLs: []string{stun}})
	}
	turn, user, password := os.Getenv("P2PREMOTE_TURN_URL"), os.Getenv("P2PREMOTE_TURN_USERNAME"), os.Getenv("P2PREMOTE_TURN_PASSWORD")
	if turn != "" || user != "" || password != "" {
		if turn == "" || user == "" || password == "" {
			log.Fatal("all three TURN environment variables are required")
		}
		cfg.ICE.ICEServers = append(cfg.ICE.ICEServers, webrtc.ICEServer{URLs: []string{turn}, Username: user, Credential: password})
	}
	switch policy {
	case "all":
	case "relay":
		if turn == "" || cfg.RequireDirect {
			log.Fatal("relay policy needs TURN credentials and conflicts with direct verification")
		}
		cfg.ICE.ICETransportPolicy = webrtc.ICETransportPolicyRelay
	default:
		log.Fatal("unknown ICE policy")
	}
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(parent, cfg.Duration)
	defer cancel()
	if err = Run(ctx, cfg); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
