package transport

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
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
	"rallycrew/internal/telemetry"
)

type Client struct {
	ViewURL, sender, seat string
	Demo                  bool
}

func (s *Server) HostClient() *Client { return &Client{s.HostURL(), s.HostSender(), "a", s.Demo} }

func Join(ctx context.Context, invite, name string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(invite))
	if err != nil || u.Scheme != "http" || u.Hostname() == "" || u.User != nil || u.Query().Get("room") == "" {
		return nil, errors.New("Нужна HTTP-ссылка приглашения RallyCrew")
	}
	u.Path = "/api/join"
	u.Fragment = ""
	body, _ := json.Marshal(map[string]any{"name": name, "desktop": true})
	req, err := http.NewRequestWithContext(ctx, "POST", u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	httpClient := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := httpClient.Do(req)
	if err != nil {
		var reqErr *url.Error
		if errors.As(err, &reqErr) {
			return nil, reqErr.Err
		}
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		return nil, fmt.Errorf("Подключение: %s %s", res.Status, strings.TrimSpace(string(data)))
	}
	var cred credentials
	if err = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&cred); err != nil {
		return nil, err
	}
	if cred.Seat != "b" || cred.Key == "" || cred.Sender == "" {
		return nil, errors.New("Неполный ответ хоста")
	}
	q := u.Query()
	q.Set("seat", cred.Seat)
	q.Set("key", cred.Key)
	u.Path = "/"
	u.RawQuery = q.Encode()
	return &Client{u.String(), cred.Sender, cred.Seat, cred.Demo}, nil
}

// Feed batches samples in capture order. After a long disconnection the sender
// resumes at the car's current position instead of replaying old network data.
type Feed struct {
	mu      sync.Mutex
	pending []telemetry.Sample
	failure string
}

func (f *Feed) Put(s telemetry.Sample) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.pending) >= 512 {
		f.pending = f.pending[:0]
	}
	f.pending = append(f.pending, s)
}
func (f *Feed) Failed(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failure = err.Error()
}
func (f *Feed) drain() ([]telemetry.Sample, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	batch := f.pending
	f.pending = nil
	return batch, f.failure
}
func (c *Client) Run(ctx context.Context, feed *Feed, demo bool, onState func(string)) {
	for ctx.Err() == nil {
		err := c.stream(ctx, feed, demo, onState)
		if ctx.Err() != nil {
			return
		}
		var dialErr *websocket.DialError
		if errors.As(err, &dialErr) {
			err = dialErr.Err
		}
		fmt.Println("Связь с комнатой:", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
func (c *Client) stream(ctx context.Context, feed *Feed, demo bool, onState func(string)) error {
	u, _ := url.Parse(c.ViewURL)
	origin := "http://" + u.Host
	u.Scheme = "ws"
	u.Path = "/sender"
	q := u.Query()
	q.Del("key")
	q.Set("sender", c.sender)
	u.RawQuery = q.Encode()
	cfg, err := websocket.NewConfig(u.String(), origin)
	if err != nil {
		return err
	}
	cfg.Dialer = &net.Dialer{Timeout: 4 * time.Second}
	ws, err := cfg.DialContext(ctx)
	if err != nil {
		return err
	}
	defer ws.Close()
	ws.MaxPayloadBytes = 4096
	stop := context.AfterFunc(ctx, func() { ws.Close() })
	defer stop()
	ticker := time.NewTicker(telemetry.DemoInterval)
	defer ticker.Stop()
	feed.drain()
	var lastID string
	tick := 0
	for {
		ws.SetDeadline(time.Now().Add(4 * time.Second))
		var pos cursor
		if err = websocket.JSON.Receive(ws, &pos); err != nil {
			return err
		}
		active := pos.Status == "running" && pos.Pilot == c.seat
		f := frame{}
		if active {
			f.Attempt = pos.Attempt
		}
		if lastID != f.Attempt {
			tick = int(pos.Elapsed/telemetry.DemoInterval.Seconds() + 0.5)
			if tick > 0 {
				tick++
			}
			lastID = f.Attempt
			// An automatic restart already accepted the first samples from the new run.
			if !active || pos.Received.IsZero() {
				feed.drain()
			}
		}
		if onState != nil && active {
			onState(f.Attempt)
		}
		if demo {
			s := telemetry.DemoSample(tick, time.Now())
			f.Samples = []telemetry.Sample{s}
			if active {
				tick++
			}
		} else {
			f.Samples, f.Error = feed.drain()
		}
		if err = websocket.JSON.Send(ws, f); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
