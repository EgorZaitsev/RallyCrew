package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
	"rallycrew/internal/history"
	"rallycrew/internal/room"
)

// Exercise the actual CLI and sockets with independent processes. Set
// RALLYCREW_TEST_EXE to run the same assertions against a release binary.
func TestChildMain(t *testing.T) {
	if os.Getenv("RALLYCREW_CHILD") != "yes" {
		return
	}
	for i, s := range os.Args {
		if s == "--" {
			os.Args = os.Args[i:]
			main()
			return
		}
	}
}

type child struct {
	cmd     *exec.Cmd
	lines   chan string
	stopped bool
}

func launch(t *testing.T, args ...string) *child {
	t.Helper()
	bin := os.Getenv("RALLYCREW_TEST_EXE")
	if bin == "" {
		bin, _ = os.Executable()
		args = append([]string{"-test.run=^TestChildMain$", "--"}, args...)
	}
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "RALLYCREW_CHILD=yes")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c := &child{cmd: cmd, lines: make(chan string, 16)}
	go func() {
		defer close(c.lines)
		scan := bufio.NewScanner(pipe)
		for scan.Scan() {
			select {
			case c.lines <- scan.Text():
			default:
			}
		}
	}()
	t.Cleanup(c.stop)
	return c
}
func (c *child) stop() {
	if !c.stopped {
		c.stopped = true
		c.cmd.Process.Kill()
		c.cmd.Wait()
	}
}
func (c *child) link(t *testing.T, prefix string) string {
	t.Helper()
	deadline := time.After(12 * time.Second)
	for {
		select {
		case s, ok := <-c.lines:
			if !ok {
				t.Fatal("process exited before " + prefix)
			}
			if strings.HasPrefix(s, prefix) {
				return strings.TrimSpace(strings.TrimPrefix(s, prefix))
			}
			t.Log(s)
		case <-deadline:
			t.Fatal("timeout waiting for " + prefix)
		}
	}
}
func endpoint(base, path string) string { u, _ := url.Parse(base); u.Path = path; return u.String() }
func watch(t *testing.T, link string) *websocket.Conn {
	t.Helper()
	u, _ := url.Parse(endpoint(link, "/ws"))
	o := "http://" + u.Host
	u.Scheme = "ws"
	w, err := websocket.Dial(u.String(), "", o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w
}
func until(t *testing.T, w *websocket.Conn, predicate func(room.Snapshot) bool) room.Snapshot {
	t.Helper()
	w.SetReadDeadline(time.Now().Add(12 * time.Second))
	for {
		var s room.Snapshot
		if err := websocket.JSON.Receive(w, &s); err != nil {
			t.Fatal(err)
		}
		if predicate(s) {
			return s
		}
	}
}
func post(t *testing.T, link, action, id string, extra map[string]any, ok bool) {
	t.Helper()
	v := map[string]any{"action": action, "attempt": id}
	for k, e := range extra {
		v[k] = e
	}
	b, _ := json.Marshal(v)
	r, err := http.Post(endpoint(link, "/api/action"), "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if (r.StatusCode == 200) != ok {
		msg, _ := io.ReadAll(r.Body)
		t.Fatalf("%s status %d %s", action, r.StatusCode, msg)
	}
}
func runs(t *testing.T, link string) []history.Run {
	t.Helper()
	r, err := http.Get(endpoint(link, "/api/history"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var runs []history.Run
	if err = json.NewDecoder(r.Body).Decode(&runs); err != nil {
		t.Fatal(err)
	}
	return runs
}
func TestTwoDesktopCrew(t *testing.T) {
	db := filepath.Join(t.TempDir(), "history.sqlite")
	host := launch(t, "demo", "-listen", "127.0.0.1:0", "-no-browser", "-db", db, "-name", "Аня")
	invite := host.link(t, "Приглашение:")
	a := host.link(t, "Личный экран:")
	bProc := launch(t, "join", "-no-browser", "-invite", invite, "-name", "Борис")
	b := bProc.link(t, "Личный экран:")
	w := watch(t, b)
	ready := until(t, w, func(s room.Snapshot) bool { return s.Members["b"].Sender && s.Attempt.Sample.Distance > 0 })
	id := ready.Attempt.ID
	w.Close()
	w = watch(t, b)
	until(t, w, func(s room.Snapshot) bool {
		return s.Attempt.ID == id && s.Attempt.Sample.Distance >= ready.Attempt.Sample.Distance
	})
	post(t, b, "finish", id, nil, false)
	post(t, a, "restart", id, nil, true)
	restarted := until(t, w, func(s room.Snapshot) bool { return s.Attempt.ID != id && s.Attempt.Sample.Distance > 0 })
	post(t, a, "finish", id, nil, false)
	post(t, a, "finish", restarted.Attempt.ID, map[string]any{"result": 71.25}, true)
	post(t, a, "finish", restarted.Attempt.ID, map[string]any{"result": 71.25}, true)
	post(t, a, "swap", "", map[string]any{"pilot": "a"}, true)
	post(t, b, "swap", "", map[string]any{"pilot": "a"}, true)
	post(t, b, "start", restarted.Attempt.ID, nil, true)
	second := until(t, w, func(s room.Snapshot) bool {
		return s.Pilot == "b" && s.Attempt.Pilot == "b" && s.Attempt.Sample.Distance > 0
	})
	post(t, b, "finish", second.Attempt.ID, nil, true)
	post(t, b, "start", second.Attempt.ID, nil, true)
	active := until(t, w, func(s room.Snapshot) bool { return s.Attempt.ID != second.Attempt.ID })
	post(t, b, "abort", active.Attempt.ID, nil, true)
	w.Close()
	bProc.stop()
	host.stop()
	reopened := launch(t, "host", "-listen", "127.0.0.1:0", "-udp", "127.0.0.1:0", "-db", db, "-no-browser")
	link := reopened.link(t, "Личный экран:")
	rr := runs(t, link)
	if len(rr) != 4 || rr[0].Status != "interrupted" || rr[1].PilotName != "Борис" || rr[1].Source != "telemetry" || rr[2].Time != 71.25 || rr[2].PilotName != "Аня" || rr[3].Status != "restart" {
		t.Fatalf("history %#v", rr)
	}
	for _, run := range rr[1:3] {
		u := endpoint(link, "/api/run") + "&id=" + url.QueryEscape(run.ID)
		res, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		var full history.Run
		err = json.NewDecoder(res.Body).Decode(&full)
		res.Body.Close()
		if err != nil || len(full.Points) < 1 {
			t.Fatal(fmt.Sprintf("points for %s: %v", run.PilotName, err))
		}
	}
}
