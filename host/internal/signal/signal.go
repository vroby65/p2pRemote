// SPDX-License-Identifier: AGPL-3.0
// Package signal implements the small Socket.IO 4 / Engine.IO 4 WebSocket-only
// subset used by MiroTalk P2P. No polling, binary events or namespaces are used.
package signal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Event struct {
	Name string
	Data json.RawMessage
}
type Client struct {
	conn    *websocket.Conn
	mu      sync.Mutex
	Events  chan Event
	Errors  chan error
	timeout time.Duration
}

func Dial(ctx context.Context, endpoint string) (*Client, error) {
	return dial(ctx, endpoint, websocket.Dialer{HandshakeTimeout: 10 * time.Second})
}
func dial(ctx context.Context, endpoint string, d websocket.Dialer) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("signaling must be an HTTPS origin without credentials or query")
	}
	u.Scheme = "wss"
	u.Path = "/socket.io/"
	u.RawQuery = "EIO=4&transport=websocket"
	conn, _, err := d.DialContext(ctx, u.String(), nil)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(1 << 20)
	c := &Client{conn: conn, Events: make(chan Event, 32), Errors: make(chan error, 1), timeout: 45 * time.Second}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, raw, err := conn.ReadMessage()
	if err != nil {
		conn.Close()
		return nil, err
	}
	var hello struct {
		PingInterval int `json:"pingInterval"`
		PingTimeout  int `json:"pingTimeout"`
	}
	if len(raw) < 2 || raw[0] != '0' || json.Unmarshal(raw[1:], &hello) != nil || hello.PingInterval <= 0 || hello.PingTimeout <= 0 {
		conn.Close()
		return nil, errors.New("invalid Engine.IO OPEN")
	}
	c.timeout = time.Duration(hello.PingInterval+hello.PingTimeout) * time.Millisecond
	if c.timeout > 2*time.Minute {
		c.timeout = 2 * time.Minute
	}
	if err = c.write("40"); err != nil {
		conn.Close()
		return nil, err
	}
	for {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		_, raw, err = conn.ReadMessage()
		if err != nil {
			conn.Close()
			return nil, err
		}
		if strings.HasPrefix(string(raw), "40") {
			break
		}
		if len(raw) > 0 && raw[0] == '2' {
			if err = c.write("3" + string(raw[1:])); err != nil {
				conn.Close()
				return nil, err
			}
			continue
		}
		conn.Close()
		return nil, errors.New("Socket.IO connection refused")
	}
	go c.readLoop()
	return c, nil
}
func (c *Client) Close() error { return c.conn.Close() }
func (c *Client) write(raw string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteMessage(websocket.TextMessage, []byte(raw))
}
func (c *Client) Emit(name string, data any) error {
	raw, err := json.Marshal([]any{name, data})
	if err != nil {
		return err
	}
	return c.write("42" + string(raw))
}
func Parse(raw []byte) (Event, error) {
	var fields []json.RawMessage
	if len(raw) < 3 || string(raw[:2]) != "42" || json.Unmarshal(raw[2:], &fields) != nil || len(fields) != 2 {
		return Event{}, errors.New("invalid Socket.IO event")
	}
	var name string
	if err := json.Unmarshal(fields[0], &name); err != nil {
		return Event{}, err
	}
	return Event{name, fields[1]}, nil
}
func (c *Client) readLoop() {
	for {
		_ = c.conn.SetReadDeadline(time.Now().Add(c.timeout))
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			c.Errors <- err
			return
		}
		if len(raw) > 0 && raw[0] == '2' {
			if err = c.write("3" + string(raw[1:])); err != nil {
				c.Errors <- err
				return
			}
			continue
		}
		if string(raw) == "41" || string(raw) == "1" || strings.HasPrefix(string(raw), "44") {
			c.Errors <- errors.New("signaling disconnected")
			return
		}
		if !strings.HasPrefix(string(raw), "42") {
			continue
		}
		event, err := Parse(raw)
		if err != nil {
			c.Errors <- err
			return
		}
		select {
		case c.Events <- event:
		default:
			c.Errors <- fmt.Errorf("signaling event queue full")
			return
		}
	}
}
