package transport

import (
	"context"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"golang.org/x/net/websocket"
	"rallycrew/internal/room"
)

func testCrew(t *testing.T) (*Server, *Client) {
	t.Helper()
	httpServer := httptest.NewUnstartedServer(nil)
	hub := New(room.New(nil, true), nil, "http://"+httpServer.Listener.Addr().String(), true)
	httpServer.Config.Handler = hub.Handler()
	httpServer.Start()
	t.Cleanup(httpServer.Close)
	guest, err := Join(t.Context(), hub.Invite, "Борис")
	if err != nil {
		t.Fatal(err)
	}
	return hub, guest
}

func openView(t *testing.T, guest *Client, heartbeat bool) *websocket.Conn {
	t.Helper()
	u, _ := url.Parse(guest.ViewURL)
	u.Scheme, u.Path = "ws", "/ws"
	if heartbeat {
		q := u.Query()
		q.Set("heartbeat", "1")
		u.RawQuery = q.Encode()
	}
	conn, err := websocket.Dial(u.String(), "", "http://"+u.Host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	var state room.Snapshot
	conn.SetReadDeadline(time.Now().Add(time.Second))
	if err = websocket.JSON.Receive(conn, &state); err != nil {
		t.Fatal(err)
	}
	return conn
}

func waitGuest(t *testing.T, hub *Server, within time.Duration, want room.Member) {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		got := hub.Room.Snapshot().Members["b"]
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("guest = %+v, want %+v", got, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCloseTabsAndSenderIndependently(t *testing.T) {
	hub, guest := testCrew(t)
	first := openView(t, guest, true)
	second := openView(t, guest, true)
	exe, quit := context.WithCancel(t.Context())
	defer quit()
	go guest.Run(exe, &Feed{}, true, nil)
	const prompt = time.Second
	all := room.Member{Name: "Борис", Online: true, Sender: true, Signal: true}
	waitGuest(t, hub, prompt, all)
	first.Close()
	quit()
	viewOnly := room.Member{Name: "Борис", Online: true}
	waitGuest(t, hub, prompt, viewOnly)
	second.Close()
	offline := room.Member{Name: "Борис"}
	waitGuest(t, hub, prompt, offline)

	reconnected := openView(t, guest, true)
	waitGuest(t, hub, prompt, viewOnly)
	exe2, quit2 := context.WithCancel(t.Context())
	defer quit2()
	go guest.Run(exe2, &Feed{}, false, nil)
	withoutGame := room.Member{Name: "Борис", Online: true, Sender: true}
	waitGuest(t, hub, prompt, withoutGame)
	reconnected.Close()
	waitGuest(t, hub, prompt, withoutGame)
	quit2()
	waitGuest(t, hub, prompt, offline)
}

func TestViewThatStopsRespondingExpires(t *testing.T) {
	t.Parallel()
	hub, guest := testCrew(t)
	conn := openView(t, guest, true)
	waitGuest(t, hub, time.Second, room.Member{Name: "Борис", Online: true})
	// TCP remains open and buffers outgoing snapshots, but the client has frozen.
	waitGuest(t, hub, 6*time.Second, room.Member{Name: "Борис"})
	conn.Close()
}

func TestLegacyReadOnlyViewContinuesUntilClosed(t *testing.T) {
	t.Parallel()
	hub, guest := testCrew(t)
	tab := openView(t, guest, false)
	through := time.Now().Add(4500 * time.Millisecond)
	tab.SetReadDeadline(through.Add(time.Second))
	for time.Now().Before(through) {
		var state room.Snapshot
		if err := websocket.JSON.Receive(tab, &state); err != nil {
			t.Fatalf("legacy viewer disconnected: %v", err)
		}
		if !state.Members["b"].Online {
			t.Fatal("connected legacy viewer marked offline")
		}
	}
	tab.Close()
	waitGuest(t, hub, time.Second, room.Member{Name: "Борис"})
}

func TestSenderThatStopsRespondingCanReconnect(t *testing.T) {
	t.Parallel()
	hub, guest := testCrew(t)
	u, _ := url.Parse(guest.ViewURL)
	u.Scheme, u.Path = "ws", "/sender"
	q := u.Query()
	q.Del("key")
	q.Set("sender", guest.sender)
	u.RawQuery = q.Encode()
	stalled, err := websocket.Dial(u.String(), "", "http://"+u.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	waitGuest(t, hub, time.Second, room.Member{Name: "Борис", Online: true, Sender: true})
	waitGuest(t, hub, 6*time.Second, room.Member{Name: "Борис"})
	ctx, quit := context.WithCancel(t.Context())
	defer quit()
	go guest.Run(ctx, &Feed{}, true, nil)
	waitGuest(t, hub, time.Second, room.Member{Name: "Борис", Online: true, Sender: true, Signal: true})
}
