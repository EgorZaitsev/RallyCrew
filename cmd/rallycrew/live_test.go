package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"rallycrew/internal/history"
	"rallycrew/internal/room"
)

func TestUDPCaptureThroughRoomAndReplay(t *testing.T) {
	dir := t.TempDir()
	capPath := filepath.Join(dir, "stage.jsonl")
	// The host normally binds 20777. Pick an ephemeral port to coexist with a game.
	reservation, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dest := reservation.LocalAddr().String()
	reservation.Close()
	var expected []history.Point
	for i, source := range [][]string{{"-capture", capPath, "-udp", dest}, {"-replay", capPath}} {
		host := launch(t, append([]string{"host", "-listen", "127.0.0.1:0", "-no-browser", "-db", filepath.Join(dir, "live.sqlite")}, source...)...)
		link := host.link(t, "Личный экран:")
		w := watch(t, link)
		until(t, w, func(s room.Snapshot) bool { return s.Members["a"].Sender })
		res, err := http.Post(endpoint(link, "/api/book")+"&track=Test&direction=Forward", "application/octet-stream", strings.NewReader("0,into\n60,4_left\n100,finish\n"))
		if err != nil {
			t.Fatal(err)
		}
		msg, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(string(msg))
		}
		post(t, link, "start", "", nil, true)
		until(t, w, func(s room.Snapshot) bool { return s.Attempt.Status == "running" })
		if i == 0 {
			c, err := net.Dial("udp4", dest)
			if err != nil {
				t.Fatal(err)
			}
			beaconDone := make(chan struct{})
			go func() {
				for {
					c.Write(make([]byte, 264))
					select {
					case <-beaconDone:
						return
					case <-time.After(25 * time.Millisecond):
					}
				}
			}()
			until(t, w, func(s room.Snapshot) bool { return !s.Attempt.Sample.Received.IsZero() })
			close(beaconDone)
			// Return both distance and time to zero mid-stream to trigger an in-game restart.
			for i := 1; i <= 31; i++ {
				tick := i
				if i >= 11 {
					tick = i - 11
				}
				pkt := make([]byte, 264)
				for offset, v := range map[int]float32{4: float32(tick) / 2, 8: float32(tick) * 5, 28: float32(tick)} {
					binary.LittleEndian.PutUint32(pkt[offset:], math.Float32bits(v))
				}
				if _, err = c.Write(pkt); err != nil {
					t.Fatal(err)
				}
				time.Sleep(25 * time.Millisecond)
			}
			// While the driver opens the finish dialog, the results screen
			// sends idle packets with the stage clock and distance cleared.
			for i := 0; i < 4; i++ {
				if _, err := c.Write(make([]byte, 264)); err != nil {
					t.Fatal(err)
				}
				time.Sleep(25 * time.Millisecond)
			}
			c.Close()
		}
		end := until(t, w, func(s room.Snapshot) bool {
			return s.Attempt.Sample.Distance == 100 && s.Attempt.Sample.Speed == 20 && s.Attempt.Sample.Time == 10
		})
		until(t, w, func(s room.Snapshot) bool {
			return !s.Members["a"].Signal && s.Attempt.Sample.Distance == 100 && s.Attempt.Status == "running"
		})
		post(t, link, "finish", end.Attempt.ID, nil, true)
		r, err := http.Get(endpoint(link, "/api/run") + "&id=" + end.Attempt.ID)
		if err != nil {
			t.Fatal(err)
		}
		var run history.Run
		err = json.NewDecoder(r.Body).Decode(&run)
		r.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(run.Points) != 21 || run.Time != 10 {
			t.Fatal(run)
		}
		if rr := runs(t, link); len(rr) < 2 || rr[1].Status != "restart" {
			t.Fatal("missing restart", rr)
		}
		if i == 0 {
			expected = run.Points
		} else if !reflect.DeepEqual(expected, run.Points) {
			t.Fatalf("capture %v replay %v", expected, run.Points)
		}
		w.Close()
		host.stop()
	}
}
