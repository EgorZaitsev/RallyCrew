package deskclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
	"rallycrew/internal/history"
	"rallycrew/internal/room"
	"rallycrew/internal/transport"
)

func waitState(t *testing.T, c *Client, want func(State, bool) bool) State {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		s, connected := c.State()
		if want(s, connected) {
			return s
		}
		time.Sleep(15 * time.Millisecond)
	}
	s, connected := c.State()
	t.Fatalf("state timed out: connected=%t pilot=%s status=%s", connected, s.Pilot, s.Attempt.Status)
	return State{}
}

func TestBrowserNavigatorTransfersSeatToDesktopAndBothFinish(t *testing.T) {
	store, err := history.Open(filepath.Join(t.TempDir(), "crew.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	srv := httptest.NewUnstartedServer(nil)
	hub := transport.New(room.New(store, true), store, "http://"+srv.Listener.Addr().String(), true)
	srv.Config.Handler = hub.Handler()
	srv.Start()
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	host, err := New(ctx, hub.HostURL())
	if err != nil {
		t.Fatal(err)
	}
	go hub.HostClient().Run(ctx, &transport.Feed{}, true, nil)
	if err := host.Action(ctx, "name", "", "", "Аня", nil); err != nil {
		t.Fatal(err)
	}
	book := filepath.Join(t.TempDir(), "участок.txt")
	if err := os.WriteFile(book, []byte("0,into\n150,finish\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := host.Book(ctx, "Уэльс & лес", "Прямое", book); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(hub.Invite)
	u.Path = "/api/join"
	res, err := http.Post(u.String(), "application/json", strings.NewReader(`{"name":"Борис","desktop":false}`))
	if err != nil {
		t.Fatal(err)
	}
	var browser struct{ Seat, Key, Sender string }
	err = json.NewDecoder(res.Body).Decode(&browser)
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || browser.Seat != "b" || browser.Key == "" || browser.Sender != "" {
		t.Fatal("browser join failed", err, res.Status)
	}
	q := u.Query()
	q.Set("seat", browser.Seat)
	q.Set("key", browser.Key)
	u.Path, u.RawQuery = "/", q.Encode()
	browserView := *u
	browserView.Scheme, browserView.Path = "ws", "/ws"
	tab, err := websocket.Dial(browserView.String(), "", "http://"+u.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer tab.Close()
	if err := websocket.Message.Send(tab, "seen"); err != nil {
		t.Fatal(err)
	}
	ready := waitState(t, host, func(s State, on bool) bool { return on && s.Members["a"].Sender && s.Members["b"].Online })
	if !ready.Demo || ready.Invite != hub.Invite || len(ready.Groups) != 2 || ready.Route != "Уэльс & лес" || ready.Members["b"].Sender {
		t.Fatal("initial crew/book invalid")
	}
	if err := host.Action(ctx, "start", "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	first := waitState(t, host, func(s State, on bool) bool { return on && s.Attempt.Sample.Distance >= 2 }).Attempt.ID
	result := 80.25
	if err := host.Action(ctx, "finish", first, "", "", &result); err != nil {
		t.Fatal(err)
	}

	guestURL := u.String()
	exeCtx, stopEXE := context.WithCancel(ctx)
	t.Cleanup(stopEXE)
	if binary := os.Getenv("RALLYCREW_TEST_EXE"); binary != "" {
		// In the release acceptance run, the actual EXE takes over the browser
		// seat. Its demo sender becomes visible to the existing host.
		proc := exec.CommandContext(exeCtx, binary, "join", "-no-browser", "-invite", guestURL)
		if err := proc.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { stopEXE(); proc.Wait() })
	} else {
		transfer, err := transport.Join(ctx, guestURL, "")
		if err != nil {
			t.Fatal(err)
		}
		guestURL = transfer.ViewURL
		go transfer.Run(exeCtx, &transport.Feed{}, true, nil)
	}
	viewCtx, closeView := context.WithCancel(ctx)
	t.Cleanup(closeView)
	guest, err := New(viewCtx, guestURL)
	if err != nil {
		t.Fatal(err)
	}
	joined := waitState(t, guest, func(s State, on bool) bool { return on && s.Members["b"].Sender })
	if guest.Seat != "b" || joined.Members["b"].Name != "Борис" || joined.Attempt.ID != first {
		t.Fatal("transfer lost crew identity or attempt")
	}
	for _, voter := range []*Client{guest, host} {
		if err := voter.Action(ctx, "swap", "", "a", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := guest.Action(ctx, "start", first, "", "", nil); err != nil {
		t.Fatal(err)
	}
	second := waitState(t, guest, func(s State, on bool) bool { return on && s.Attempt.Pilot == "b" && s.Attempt.Sample.Distance >= 2 }).Attempt.ID
	if err := guest.Action(ctx, "finish", first, "", "", nil); err == nil {
		t.Fatal("accepted stale attempt")
	}
	if err := guest.Action(ctx, "finish", second, "", "", nil); err != nil {
		t.Fatal(err)
	}
	rows, err := host.History(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].PilotName != "Борис" || rows[0].NavigatorName != "Аня" || rows[0].Source != "telemetry" ||
		rows[1].PilotName != "Аня" || rows[1].NavigatorName != "Борис" || rows[1].Time != 80.25 || rows[1].Source != "official" {
		t.Fatalf("unexpected results: %+v", rows)
	}
	for _, id := range []string{first, second} {
		full, err := guest.Run(ctx, id)
		if err != nil || full.ID != id || len(full.Points) < 2 {
			t.Fatal("missing recorded curve", err)
		}
	}
	tab.Close()
	stopEXE()
	waitState(t, host, func(s State, on bool) bool {
		b := s.Members["b"]
		return on && b.Online && !b.Sender && !b.Signal
	})
	closeView()
	waitState(t, host, func(s State, on bool) bool {
		b := s.Members["b"]
		return on && !b.Online && b.Name == "Борис"
	})
}

func TestSnapshotSurvivesDisconnectUntilNextConnection(t *testing.T) {
	pause := make(chan struct{})
	resume := make(chan struct{})
	var connections atomic.Int32
	srv := httptest.NewServer(websocket.Handler(func(c *websocket.Conn) {
		defer c.Close()
		if connections.Add(1) == 1 {
			websocket.JSON.Send(c, State{Snapshot: room.Snapshot{Route: "Первый"}})
			<-pause
			return
		}
		<-resume
		websocket.JSON.Send(c, State{Snapshot: room.Snapshot{Route: "Второй"}})
		var data string
		for websocket.Message.Receive(c, &data) == nil {
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, err := New(ctx, srv.URL+"/?room=token&seat=a&key=secret")
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, c, func(s State, on bool) bool { return on && s.Route == "Первый" })
	close(pause)
	waitState(t, c, func(s State, on bool) bool { return !on && s.Route == "Первый" })
	close(resume)
	waitState(t, c, func(s State, on bool) bool { return on && s.Route == "Второй" })
	cancel()
	waitState(t, c, func(s State, on bool) bool { return !on && s.Route == "Второй" })
}

func TestDesktopKeepsNegotiatedViewAlive(t *testing.T) {
	t.Parallel()
	srv := httptest.NewUnstartedServer(nil)
	hub := transport.New(room.New(nil, true), nil, "http://"+srv.Listener.Addr().String(), true)
	var connections atomic.Int32
	handler := hub.Handler()
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			connections.Add(1)
		}
		handler.ServeHTTP(w, r)
	})
	srv.Start()
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c, err := New(ctx, hub.HostURL())
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, c, func(s State, on bool) bool { return on && s.Heartbeat && s.Members["a"].Online })
	time.Sleep(4500 * time.Millisecond)
	st, on := c.State()
	if !on || !st.Members["a"].Online || connections.Load() != 1 {
		t.Fatal("responsive native viewer was disconnected")
	}
}

func TestHTTPErrorsKeepCredentialsPrivate(t *testing.T) {
	var redirected atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/action":
			http.Error(w, "ошибка "+r.URL.RawQuery, http.StatusConflict)
		case "/api/history":
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
		case "/elsewhere":
			redirected.Store(true)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, err := New(ctx, srv.URL+"/?room=token-private&seat=b&key=secret-private&sender=unused-private")
	if err != nil {
		t.Fatal(err)
	}
	err = c.Action(ctx, "name", "", "", "Test", nil)
	if err == nil || !strings.Contains(err.Error(), "409") || strings.Contains(err.Error(), "private") {
		t.Fatal("HTTP error leaked credentials or omitted response status")
	}
	if _, err := c.History(ctx); err == nil || redirected.Load() {
		t.Fatal("followed a redirect")
	}
	srv.Close()
	_, err = c.Run(ctx, "id")
	if err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("connection error leaked personal link")
	}
}
