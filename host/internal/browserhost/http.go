// SPDX-License-Identifier: AGPL-3.0
package browserhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/pion/datachannel"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const packetSize = 16384

// Each HTTP request owns an ordered reliable SCTP stream. Credits bound buffering
// to one request chunk and a small browser response queue, including large files.
type requestMeta struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Length  int64             `json:"length"`
}
type responseMeta struct {
	Status  int         `json:"status"`
	Headers http.Header `json:"headers"`
}
type wire struct {
	raw       datachannel.ReadWriteCloserDeadliner
	ctx       context.Context
	cancel    context.CancelFunc
	writeMu   sync.Mutex
	body      chan []byte
	credit    chan struct{}
	bodyDone  chan struct{}
	closeBody sync.Once
	endBody   sync.Once
}

func (w *wire) send(kind byte, data []byte) error {
	w.writeMu.Lock()
	defer w.writeMu.Unlock()
	w.raw.SetWriteDeadline(time.Now().Add(10 * time.Second))
	packet := make([]byte, len(data)+1)
	packet[0] = kind
	copy(packet[1:], data)
	_, err := w.raw.Write(packet)
	return err
}
func (w *wire) read() {
	defer w.cancel()
	defer w.endBody.Do(func() { close(w.body) })
	var buf [65536]byte
	ended := false
	for {
		w.raw.SetReadDeadline(time.Now().Add(2 * time.Minute))
		n, err := w.raw.Read(buf[:])
		if err != nil || n == 0 {
			return
		}
		switch buf[0] {
		case 1:
			if ended || n > packetSize+1 {
				return
			}
			data := append([]byte(nil), buf[1:n]...)
			select {
			case w.body <- data:
			case <-w.bodyDone:
			case <-w.ctx.Done():
				return
			}
		case 2:
			if ended {
				return
			}
			ended = true
			w.endBody.Do(func() { close(w.body) })
		case 4:
			select {
			case w.credit <- struct{}{}:
			default:
			}
		default:
			return
		}
	}
}

type requestBody struct {
	w       *wire
	pending []byte
}

func (b *requestBody) Read(out []byte) (int, error) {
	if len(out) == 0 {
		return 0, nil
	}
	for len(b.pending) == 0 {
		select {
		case data, ok := <-b.w.body:
			if !ok {
				return 0, io.EOF
			}
			b.pending = data
		case <-b.w.ctx.Done():
			return 0, b.w.ctx.Err()
		}
	}
	n := copy(out, b.pending)
	b.pending = b.pending[n:]
	if len(b.pending) == 0 {
		if err := b.w.send(3, nil); err != nil {
			return n, err
		}
	}
	return n, nil
}
func (b *requestBody) Close() error { b.w.closeBody.Do(func() { close(b.w.bodyDone) }); return nil }
func (p *peer) serveHTTP(raw datachannel.ReadWriteCloserDeadliner) {
	defer raw.Close()
	ctx, cancel := context.WithCancel(p.ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	raw.SetReadDeadline(time.Now().Add(10 * time.Second))
	var header [65536]byte
	n, err := raw.Read(header[:])
	if err != nil || n < 2 || header[0] != 0 {
		return
	}
	var meta requestMeta
	if json.Unmarshal(header[1:n], &meta) != nil || meta.Length < 0 || meta.Length > 1<<40 {
		return
	}
	uri, err := url.ParseRequestURI(meta.Path)
	if err != nil || !strings.HasPrefix(uri.Path, "/api/") || uri.IsAbs() || uri.Host != "" {
		return
	}
	if meta.Method != "GET" && meta.Method != "POST" && meta.Method != "DELETE" {
		return
	}
	if _, err = p.host.Authorized(p.viewerID); err != nil {
		return
	}
	w := &wire{raw: raw, ctx: ctx, cancel: cancel, body: make(chan []byte, 2), credit: make(chan struct{}, 1), bodyDone: make(chan struct{})}
	go w.read()
	tileSession, tiles := strings.CutSuffix(strings.TrimPrefix(uri.Path, "/api/sessions/"), "/tiles")
	p.mu.Lock()
	ownsTileSession := p.sessions[tileSession]
	p.mu.Unlock()
	if uri.Path == "/api/update/install" || uri.Path == "/api/direct" ||
		(tiles && strings.HasPrefix(uri.Path, "/api/sessions/") && !ownsTileSession) {
		_ = w.send(0, []byte(`{"status":403,"headers":{"Content-Type":["application/json"]}}`))
		_ = w.send(1, []byte(`{"error":"operation unavailable in p2pRemote"}`))
		_ = w.send(2, nil)
		return
	}
	body := &requestBody{w: w}
	defer body.Close()
	var requestReader io.Reader = body
	if meta.Length == 0 {
		body.Close()
		requestReader = http.NoBody
	}
	req, err := http.NewRequestWithContext(ctx, meta.Method, p.host.nativeURL+meta.Path, requestReader)
	if err != nil {
		return
	}
	req.ContentLength = meta.Length
	for name, value := range meta.Headers {
		switch strings.ToLower(name) {
		case "host", "connection", "content-length", "transfer-encoding", "authorization", "proxy-authorization", "cookie", "x-p2premote-local":
			continue
		}
		req.Header.Set(name, value)
	}
	req.Header.Set("X-p2pRemote-Local", p.host.LocalKey)
	var response *http.Response
	query := uri.Query()
	browse := uri.Path == "/api/files/browse" || uri.Path == "/api/files/destinations"
	fromHome := uri.Path == "/api/files/download" && query.Has("path")
	if meta.Method == http.MethodGet && (browse || fromHome) {
		home, _ := os.UserHomeDir()
		response = homeFiles(ctx, home, query.Get("path"), browse)
	} else {
		response, err = p.host.client.Do(req)
	}
	if err != nil {
		_ = w.send(0, []byte(`{"status":502,"headers":{"Content-Type":["application/json"]}}`))
		_ = w.send(1, []byte(`{"error":"native host unavailable"}`))
		_ = w.send(2, nil)
		return
	}
	defer response.Body.Close()
	if meta.Method == "POST" && uri.Path == "/api/offer" && response.StatusCode/100 == 2 {
		data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if err != nil {
			return
		}
		var answer struct {
			ID string `json:"sessionID"`
		}
		if json.Unmarshal(data, &answer) == nil && answer.ID != "" {
			p.mu.Lock()
			p.sessions[answer.ID] = true
			p.mu.Unlock()
		}
		response.Body = io.NopCloser(bytes.NewReader(data))
	}
	headers := response.Header.Clone()
	for _, key := range []string{"Set-Cookie", "Connection", "Transfer-Encoding"} {
		headers.Del(key)
	}
	data, _ := json.Marshal(responseMeta{Status: response.StatusCode, Headers: headers})
	if len(data) > 65535 || w.send(0, data) != nil {
		return
	}
	var chunk [packetSize]byte
	for {
		n, e := response.Body.Read(chunk[:])
		if n > 0 {
			if w.send(1, chunk[:n]) != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-w.credit:
			}
		}
		if e != nil {
			if errors.Is(e, io.EOF) {
				_ = w.send(2, nil)
			}
			return
		}
	}
}
func (p *peer) cleanupSessions() {
	p.mu.Lock()
	ids := make([]string, 0, len(p.sessions))
	for id := range p.sessions {
		ids = append(ids, id)
	}
	p.sessions = map[string]bool{}
	p.mu.Unlock()
	for _, id := range ids {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		req, err := http.NewRequestWithContext(ctx, "DELETE", p.host.nativeURL+"/api/sessions/"+url.PathEscape(id), nil)
		if err == nil {
			req.Header.Set("X-p2pRemote-Local", p.host.LocalKey)
			res, e := p.host.client.Do(req)
			if e == nil {
				res.Body.Close()
			}
		}
		cancel()
	}
}
