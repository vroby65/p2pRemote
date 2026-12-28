// SPDX-License-Identifier: AGPL-3.0
package browserhost

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/pion/webrtc/v4"
	"github.com/vroby65/p2pRemote/host/internal/webauth"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	Signal    string `json:"signal"`
	Room      string `json:"room"`
	ViewerURL string `json:"viewer_url"`
	STUN      string `json:"stun"`
}
type Host struct {
	nativeURL string
	client    *http.Client
	Config    Config
	Dir       string
	Key       ed25519.PrivateKey
	ICE       webrtc.Configuration
	LocalKey  string
}

func (cfg Config) Validate() error {
	endpoint, err := url.Parse(cfg.Signal)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || (endpoint.Path != "" && endpoint.Path != "/") {
		return errors.New("signaling must be an HTTPS origin")
	}
	if cfg.Room == "" || len(cfg.Room) > 128 || strings.ContainsAny(cfg.Room, "/\\?#") {
		return errors.New("invalid room")
	}

	viewer, err := url.Parse(cfg.ViewerURL)
	if err != nil || viewer.Host == "" || viewer.User != nil || viewer.Fragment != "" || (viewer.Scheme != "https" && !(viewer.Scheme == "http" && (viewer.Hostname() == "localhost" || viewer.Hostname() == "127.0.0.1"))) {
		return errors.New("viewer must use HTTPS, or HTTP on localhost")
	}
	return nil
}

func Load(dir string) (*Host, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if err = cfg.Validate(); err != nil {
		return nil, err
	}
	private, err := webauth.Load(filepath.Join(dir, "identity.pem"), filepath.Join(dir, "identity.key"))
	if err != nil {
		return nil, err
	}
	h := &Host{Config: cfg, Dir: dir, Key: private, nativeURL: "http://127.0.0.1:7446", client: &http.Client{Transport: &http.Transport{MaxIdleConns: 8, MaxIdleConnsPerHost: 4, MaxConnsPerHost: 8, IdleConnTimeout: 60 * time.Second, ResponseHeaderTimeout: 30 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if cfg.STUN != "" {
		h.ICE.ICEServers = append(h.ICE.ICEServers, webrtc.ICEServer{URLs: []string{cfg.STUN}})
	}
	turn, user, password := os.Getenv("P2PREMOTE_TURN_URL"), os.Getenv("P2PREMOTE_TURN_USERNAME"), os.Getenv("P2PREMOTE_TURN_PASSWORD")
	if turn != "" || user != "" || password != "" {
		if turn == "" || user == "" || password == "" {
			return nil, errors.New("all TURN environment variables are required")
		}
		h.ICE.ICEServers = append(h.ICE.ICEServers, webrtc.ICEServer{URLs: []string{turn}, Username: user, Credential: password})
	}
	return h, nil
}
func (h *Host) Authorized(id string) (ed25519.PublicKey, error) {
	invitation, err := readInvitation(h.Dir)
	if err == nil {
		key := invitation.Public().Key.(ed25519.PublicKey)
		if webauth.KeyID(key) == id {
			return key, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(h.Dir, "authorized.json"))
	if err != nil {
		return nil, err
	}
	var keys []string
	if err = json.Unmarshal(raw, &keys); err != nil {
		return nil, err
	}
	for _, value := range keys {
		key, err := base64.RawURLEncoding.DecodeString(value)
		if err == nil && len(key) == ed25519.PublicKeySize && webauth.KeyID(key) == id {
			return ed25519.PublicKey(key), nil
		}
	}
	return nil, errors.New("viewer key is not authorized")
}
