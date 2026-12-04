package main

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/websocket"
	"rallycrew/internal/history"
	"rallycrew/internal/room"
)

func TestReturningToMenuClosesOldRoom(t *testing.T) {
	ctx, leave := context.WithCancel(context.Background())
	var tasks sync.WaitGroup
	t.Cleanup(func() { leave(); tasks.Wait() })
	o := defaults()
	o.mode = "demo"
	o.demo = true
	o.bind = "127.0.0.1:0"
	o.db = filepath.Join(t.TempDir(), "history.sqlite")
	link, err := session(ctx, o, &tasks)
	if err != nil {
		t.Fatal(err)
	}
	guest := watch(t, link)
	st := until(t, guest, func(s room.Snapshot) bool { return s.Attempt.Sample.Distance > 0 })
	leave()
	tasks.Wait()
	guest.SetReadDeadline(time.Now().Add(time.Second))
	for {
		var snapshot room.Snapshot
		if err := websocket.JSON.Receive(guest, &snapshot); err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				t.Fatal("old room retained the guest connection")
			}
			break
		}
	}
	store, err := history.Open(o.db)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	run, err := store.Get(st.Attempt.ID)
	if err != nil || run.Status != "interrupted" || len(run.Points) == 0 {
		t.Fatalf("history after leave: %v %v", run, err)
	}
}
