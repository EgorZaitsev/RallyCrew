package transport

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
	"rallycrew/internal/history"
	"rallycrew/internal/roadbook"
	"rallycrew/internal/room"
	"rallycrew/internal/telemetry"
	"rallycrew/internal/webui"
)

type Server struct {
	Room     *room.Room
	Store    *history.Store
	Invite   string
	Token    string
	Demo     bool
	mu       sync.Mutex
	keys     map[string]string
	senders  map[string]string
	attached map[string]bool
	faults   map[string]string
}

type credentials struct {
	Demo   bool   `json:"demo"`
	Seat   string `json:"seat"`
	Key    string `json:"key"`
	Sender string `json:"sender,omitempty"`
}

func secret() string {
	var b [24]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func New(r *room.Room, store *history.Store, base string, demo bool) *Server {
	token := secret()
	return &Server{Room: r, Store: store, Token: token, Invite: base + "/?room=" + token, Demo: demo, keys: map[string]string{"a": secret()}, senders: map[string]string{"a": secret()}, attached: make(map[string]bool), faults: make(map[string]string)}
}

func equal(a, b string) bool         { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func (s *Server) HostURL() string    { return s.Invite + "&seat=a&key=" + s.keys["a"] }
func (s *Server) HostSender() string { return s.senders["a"] }
func (s *Server) seat(r *http.Request) string {
	q := r.URL.Query()
	s.mu.Lock()
	defer s.mu.Unlock()
	id := q.Get("seat")
	if equal(s.keys[id], q.Get("key")) {
		return id
	}
	return ""
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, err error) { http.Error(w, err.Error(), http.StatusBadRequest) }
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	assets, _ := fs.Sub(webui.Files, "static")
	mux.Handle("/", http.FileServer(http.FS(assets)))
	mux.HandleFunc("POST /api/join", s.join)
	mux.HandleFunc("POST /api/action", s.action)
	mux.HandleFunc("POST /api/book", s.book)
	mux.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		runs, err := s.Store.List()
		if err != nil {
			problem(w, err)
			return
		}
		reply(w, runs)
	})
	mux.HandleFunc("GET /api/run", func(w http.ResponseWriter, r *http.Request) {
		run, err := s.Store.Get(r.URL.Query().Get("id"))
		if err != nil {
			problem(w, err)
			return
		}
		reply(w, run)
	})
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		seat := s.seat(r)
		heartbeat := r.URL.Query().Get("heartbeat") == "1"
		websocket.Handler(func(c *websocket.Conn) {
			defer c.Close()
			stop := context.AfterFunc(r.Context(), func() { c.Close() })
			defer stop()
			if seat != "" {
				leave := s.Room.OpenView(seat)
				defer leave()
			}
			closed := make(chan struct{})
			go func() {
				defer close(closed)
				c.MaxPayloadBytes = 16
				for {
					if heartbeat {
						c.SetReadDeadline(time.Now().Add(4 * time.Second))
					}
					var ack string
					if websocket.Message.Receive(c, &ack) != nil || ack != "seen" {
						return
					}
				}
			}()
			tick := time.NewTicker(200 * time.Millisecond)
			defer tick.Stop()
			for {
				c.SetWriteDeadline(time.Now().Add(4 * time.Second))
				v := struct {
					room.Snapshot
					Demo         bool              `json:"demo"`
					Invite       string            `json:"invite"`
					SourceErrors map[string]string `json:"sourceErrors"`
					Heartbeat    bool              `json:"heartbeat,omitempty"`
				}{s.Room.Snapshot(), s.Demo, s.Invite, s.errors(), heartbeat}
				if websocket.JSON.Send(c, v) != nil {
					return
				}
				select {
				case <-closed:
					return
				case <-tick.C:
				}
			}
		}).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /sender", s.sender)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		path := r.URL.Path
		if strings.HasPrefix(path, "/api/") || path == "/ws" || path == "/sender" {
			if !equal(s.Token, r.URL.Query().Get("room")) {
				http.Error(w, "Неверная ссылка комнаты", 403)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, e := url.Parse(origin)
				if e != nil || !strings.EqualFold(u.Host, r.Host) {
					http.Error(w, "Источник запроса отклонён", 403)
					return
				}
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) join(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name    string
		Desktop bool
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		problem(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	q := r.URL.Query()
	if s.keys["b"] != "" && !(q.Get("seat") == "b" && equal(s.keys["b"], q.Get("key"))) {
		http.Error(w, "Место занято. Используйте персональную ссылку из экрана штурмана.", 409)
		return
	}
	if err := s.Room.Presence("b", strings.TrimSpace(in.Name), false); err != nil {
		problem(w, err)
		return
	}
	if s.keys["b"] == "" {
		s.keys["b"] = secret()
	}
	out := credentials{Demo: s.Demo, Seat: "b", Key: s.keys["b"]}
	if in.Desktop {
		if s.senders["b"] == "" {
			s.senders["b"] = secret()
		}
		out.Sender = s.senders["b"]
	}
	reply(w, out)
}
func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	actor := s.seat(r)
	if actor == "" {
		http.Error(w, "Войдите в экипаж", 403)
		return
	}
	var v struct {
		Action, Attempt, Name, Pilot string
		Result                       *float64
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&v); err != nil {
		problem(w, err)
		return
	}
	var err error
	switch v.Action {
	case "start":
		_, err = s.Room.Start(actor, v.Attempt)
	case "finish":
		err = s.Room.Finish(actor, v.Attempt, v.Result)
	case "abort":
		err = s.Room.Interrupt(actor, v.Attempt)
	case "restart":
		if !s.Demo {
			err = errors.New("Перезапустите участок в игре")
		} else {
			_, err = s.Room.Restart(actor, v.Attempt)
		}
	case "swap":
		err = s.Room.Swap(actor, v.Pilot)
	case "name":
		err = s.Room.Rename(actor, v.Name)
	default:
		err = errors.New("Неизвестное действие")
	}
	if err != nil {
		problem(w, err)
		return
	}
	reply(w, s.Room.Snapshot())
}
func (s *Server) book(w http.ResponseWriter, r *http.Request) {
	if s.seat(r) != "a" {
		http.Error(w, "Книгу выбирает хост", 403)
		return
	}
	groups, err := roadbook.Parse(http.MaxBytesReader(w, r.Body, 2<<20))
	if err == nil {
		q := r.URL.Query()
		err = s.Room.SetRoute("a", q.Get("track"), q.Get("direction"), groups)
	}
	if err != nil {
		problem(w, err)
		return
	}
	reply(w, s.Room.Snapshot())
}

type cursor struct {
	Pilot, Attempt, Status string
	Elapsed                float64
	Received               time.Time
}
type frame struct {
	Attempt string
	Samples []telemetry.Sample
	Error   string
}

func (s *Server) sender(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	seat := q.Get("seat")
	s.mu.Lock()
	valid := equal(s.senders[seat], q.Get("sender")) && !s.attached[seat]
	if valid {
		s.attached[seat] = true
	}
	s.mu.Unlock()
	if !valid {
		http.Error(w, "Отправитель уже подключён или ключ неверен", 403)
		return
	}
	defer func() { s.mu.Lock(); delete(s.attached, seat); s.mu.Unlock() }()
	websocket.Handler(func(c *websocket.Conn) {
		defer c.Close()
		defer func() {
			s.Room.SenderDisconnected(seat)
			s.mu.Lock()
			delete(s.faults, seat)
			s.mu.Unlock()
		}()
		stop := context.AfterFunc(r.Context(), func() { c.Close() })
		defer stop()
		c.MaxPayloadBytes = 128 << 10
		for {
			s.Room.Presence(seat, "", true)
			st := s.Room.Snapshot()
			c.SetDeadline(time.Now().Add(4 * time.Second))
			if websocket.JSON.Send(c, cursor{st.Pilot, st.Attempt.ID, st.Attempt.Status, st.Attempt.Sample.Time, st.Attempt.Sample.Received}) != nil {
				return
			}
			var f frame
			if websocket.JSON.Receive(c, &f) != nil {
				return
			}
			s.mu.Lock()
			s.faults[seat] = f.Error
			s.mu.Unlock()
			if len(f.Samples) > 0 {
				if st.Pilot == seat && st.Attempt.Status == "running" && f.Attempt == st.Attempt.ID {
					if err := s.Room.Frames(seat, f.Attempt, f.Samples); err != nil {
						fmt.Println("Кадр:", err)
					}
				} else {
					s.Room.Signal(seat)
				}
			}
		}
	}).ServeHTTP(w, r)
}
func (s *Server) errors() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]string{"a": s.faults["a"], "b": s.faults["b"]}
}
