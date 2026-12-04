// Package deskclient connects the native controls to the same room as the browser.
package deskclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
	"rallycrew/internal/history"
	"rallycrew/internal/room"
)

type State struct {
	room.Snapshot
	Demo         bool              `json:"demo"`
	Invite       string            `json:"invite"`
	SourceErrors map[string]string `json:"sourceErrors"`
	Heartbeat    bool              `json:"heartbeat,omitempty"`
}

type Client struct {
	Seat string

	life      context.Context
	base      url.URL
	mu        sync.RWMutex
	latest    State
	connected bool
}

// Use direct connections for VPN addresses, and keep personal links on the original host.
var roomHTTP = &http.Client{
	Timeout:       10 * time.Second,
	Transport:     &http.Transport{IdleConnTimeout: 30 * time.Second},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func New(ctx context.Context, viewURL string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(viewURL))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "http" {
		return nil, errors.New("нужна личная HTTP-ссылка участника")
	}
	q := u.Query()
	seat, token, key := q.Get("seat"), q.Get("room"), q.Get("key")
	if (seat != "a" && seat != "b") || token == "" || key == "" {
		return nil, errors.New("в ссылке отсутствуют данные участника")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c := &Client{Seat: seat, life: ctx, base: url.URL{Scheme: "http", Host: u.Host,
		RawQuery: url.Values{"room": {token}, "seat": {seat}, "key": {key}}.Encode()}}
	go c.watch()
	return c, nil
}

// State returns the last received snapshot, even during reconnection. Its maps
// and slices are immutable and may be retained by the rendering goroutine.
func (c *Client) State() (State, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.latest, c.connected
}

func (c *Client) watch() {
	for c.life.Err() == nil {
		c.readStream()
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		select {
		case <-c.life.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (c *Client) readStream() {
	u := c.base
	u.Scheme, u.Path = "ws", "/ws"
	q := u.Query()
	q.Set("heartbeat", "1")
	u.RawQuery = q.Encode()
	cfg, err := websocket.NewConfig(u.String(), "http://"+u.Host)
	if err != nil {
		return
	}
	cfg.Dialer = &net.Dialer{Timeout: 4 * time.Second}
	handshake, cancel := context.WithTimeout(c.life, 5*time.Second)
	ws, err := cfg.DialContext(handshake)
	cancel()
	if err != nil {
		return
	}
	defer ws.Close()
	stop := context.AfterFunc(c.life, func() { ws.Close() })
	defer stop()
	// The full route is included with every room snapshot.
	ws.MaxPayloadBytes = 32 << 20
	var lastAck time.Time
	for c.life.Err() == nil {
		var next State
		ws.SetReadDeadline(time.Now().Add(4 * time.Second))
		if err := websocket.JSON.Receive(ws, &next); err != nil {
			return
		}
		if next.Heartbeat && time.Since(lastAck) >= time.Second {
			ws.SetWriteDeadline(time.Now().Add(4 * time.Second))
			if websocket.Message.Send(ws, "seen") != nil {
				return
			}
			lastAck = time.Now()
		}
		c.mu.Lock()
		c.latest, c.connected = next, true
		c.mu.Unlock()
	}
}

func (c *Client) Action(ctx context.Context, action, attempt, pilot, name string, result *float64) error {
	body, err := json.Marshal(struct {
		Action, Attempt, Pilot, Name string
		Result                       *float64
	}{action, attempt, pilot, name, result})
	if err != nil {
		return err
	}
	return c.request(ctx, http.MethodPost, "/api/action", nil, "application/json", bytes.NewReader(body), nil)
}

func (c *Client) Book(ctx context.Context, track, direction, filePath string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	return c.request(ctx, http.MethodPost, "/api/book", url.Values{"track": {track}, "direction": {direction}}, "text/plain; charset=utf-8", f, nil)
}

func (c *Client) History(ctx context.Context) ([]history.Run, error) {
	var rows []history.Run
	err := c.request(ctx, http.MethodGet, "/api/history", nil, "", nil, &rows)
	return rows, err
}

func (c *Client) Run(ctx context.Context, id string) (history.Run, error) {
	var run history.Run
	err := c.request(ctx, http.MethodGet, "/api/run", url.Values{"id": {id}}, "", nil, &run)
	return run, err
}

func (c *Client) request(ctx context.Context, method, path string, extra url.Values, contentType string, body io.Reader, out any) error {
	if err := c.life.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(c.life, cancel)
	defer stop()
	u := c.base
	u.Path = path
	q := u.Query()
	for k, v := range extra {
		q[k] = v
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return errors.New("не удалось сформировать запрос комнаты")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Origin", "http://"+u.Host)
	res, err := roomHTTP.Do(req)
	if err != nil {
		// net/http wraps errors with the full request URL, including credentials.
		var wrapped *url.Error
		if errors.As(err, &wrapped) {
			err = wrapped.Err
		}
		return fmt.Errorf("связь с комнатой: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		detail := strings.TrimSpace(string(message))
		for _, key := range []string{"room", "key"} {
			secret := q.Get(key)
			detail = strings.ReplaceAll(detail, url.QueryEscape(secret), "…")
			detail = strings.ReplaceAll(detail, secret, "…")
		}
		return errors.New(strings.TrimSpace("комната HTTP " + strconv.Itoa(res.StatusCode) + " " + detail))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(out)
}
