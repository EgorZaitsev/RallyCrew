package room

import (
	"rallycrew/internal/history"
	"rallycrew/internal/telemetry"
	"testing"
	"time"
)

func TestPauseTimeoutAndReconnect(t *testing.T) {
	db, err := history.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	now := time.Now()
	r.now = func() time.Time { return now }
	if err := r.Presence("a", "", true); err != nil {
		t.Fatal(err)
	}
	id, err := r.Start("a", "")
	if err != nil {
		t.Fatal(err)
	}
	frame := telemetry.Sample{Time: 5, Distance: 40, Speed: 0, Received: now}
	if err = r.Frame("a", id, frame); err != nil {
		t.Fatal(err)
	}
	now = now.Add(1500 * time.Millisecond)
	frame.Received = now
	if err = r.Frame("a", id, frame); err != nil {
		t.Fatal(err)
	}
	if !r.Snapshot().Attempt.Paused {
		t.Fatal("pause not shown")
	}
	now = now.Add(9 * time.Second)
	snap := r.Snapshot()
	if snap.Members["a"].Signal || snap.Members["a"].Sender || snap.Attempt.Paused || snap.Attempt.ID != id || snap.Attempt.Sample.Distance != 40 {
		t.Fatal(snap)
	}
	frame.Time = 6
	frame.Distance = 45
	frame.Received = now
	if err = r.Frame("a", id, frame); err != nil {
		t.Fatal(err)
	}
	if !r.Snapshot().Members["a"].Signal || r.Snapshot().Attempt.Paused {
		t.Fatal("stale liveness")
	}
	if err = r.Interrupt("a", id); err != nil {
		t.Fatal(err)
	}
	saved, err := db.Get(id)
	if err != nil || saved.Status != "interrupted" || len(saved.Points) != 2 {
		t.Fatal(saved, err)
	}
}

func TestLiveRoomRequiresBook(t *testing.T) {
	r := New(nil, false)
	if err := r.Presence("a", "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Start("a", ""); err == nil {
		t.Fatal("live room started without imported book")
	}
}

func TestActiveCheckpoint(t *testing.T) {
	db, err := history.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	now := time.Now()
	r.now = func() time.Time { return now }
	if err := r.Presence("a", "", true); err != nil {
		t.Fatal(err)
	}
	id, err := r.Start("a", "")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(6 * time.Second)
	if err := r.Frame("a", id, telemetry.Sample{Time: 5, Distance: 40, Speed: 7, Received: now}); err != nil {
		t.Fatal(err)
	}
	saved, err := db.Get(id)
	if err != nil || saved.Time != 5 || len(saved.Points) != 1 {
		t.Fatal(saved, err)
	}
}

func TestFramesCarryRestartWithinBatch(t *testing.T) {
	db, err := history.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	if err := r.Presence("a", "", true); err != nil {
		t.Fatal(err)
	}
	id, err := r.Start("a", "")
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	batch := []telemetry.Sample{
		{Time: 20, Distance: 180, Received: t0},
		{Time: 0, Distance: 0, Received: t0.Add(time.Millisecond)},
		{Time: 1, Distance: 7, Received: t0.Add(2 * time.Millisecond)},
	}
	if err := r.Frames("a", id, batch); err != nil {
		t.Fatal(err)
	}
	attempt := r.Snapshot().Attempt
	if attempt.ID == id || attempt.Sample.Distance != 7 {
		t.Fatal(attempt)
	}
	if err := r.Frames("a", id, batch); err == nil {
		t.Fatal("accepted replay for old attempt")
	}
}

func TestFinishAfterGameClearsStageCounters(t *testing.T) {
	db, err := history.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	if err := r.Presence("a", "", true); err != nil {
		t.Fatal(err)
	}
	id, err := r.Start("a", "")
	if err != nil {
		t.Fatal(err)
	}
	end := telemetry.Sample{Time: 326.804, Distance: 7144.43, Received: time.Now()}
	if err := r.Frame("a", id, end); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		menu := telemetry.Sample{Received: end.Received.Add(time.Duration(i) * time.Second)}
		if err := r.Frame("a", r.Snapshot().Attempt.ID, menu); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Finish("a", r.Snapshot().Attempt.ID, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := db.List()
	if err != nil || len(rows) != 1 || rows[0].ID != id || rows[0].Status != "finished" || rows[0].RawTime != end.Time {
		t.Fatal(rows, err)
	}
	saved, err := db.Get(id)
	if err != nil || saved.Time != end.Time || len(saved.Points) != 1 || saved.Points[0].Distance != end.Distance {
		t.Fatal(saved, err)
	}
}

func TestTwoDrivers(t *testing.T) {
	db, err := history.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.Presence("a", "Аня", true))
	must(r.Presence("b", "Борис", false))
	id, err := r.Start("a", "")
	must(err)
	if _, err := r.Start("a", ""); err == nil && r.Snapshot().Attempt.ID != id {
		t.Fatal("duplicate start")
	}
	tm := time.Now()
	sample := telemetry.Sample{Time: 42, Distance: 200, Speed: 5, Received: tm}
	must(r.Frame("a", id, sample))
	if err := r.Frame("b", id, sample); err == nil {
		t.Fatal("accepted wrong driver")
	}
	sample.Received = tm.Add(time.Second)
	sample.Time = 0
	sample.Distance = 0
	must(r.Frame("a", id, sample))
	if r.Snapshot().Attempt.ID != id {
		t.Fatal("restart before the new stage clock started")
	}
	sample.Received = sample.Received.Add(time.Millisecond)
	sample.Time = 0.1
	must(r.Frame("a", id, sample))
	next := r.Snapshot().Attempt.ID
	if next == id {
		t.Fatal("restart missing")
	}
	if err := r.Frame("a", id, sample); err == nil {
		t.Fatal("stale frame accepted")
	}
	sample.Received = tm.Add(2 * time.Second)
	sample.Time = 25
	sample.Distance = 100
	must(r.Frame("a", next, sample))
	official := 35.0
	must(r.Finish("a", next, &official))
	must(r.Finish("a", next, &official))
	must(r.Swap("a", "a"))
	if err := r.Swap("b", "a"); err == nil {
		t.Fatal("browser-only driver")
	}
	must(r.Presence("b", "", true))
	must(r.Swap("b", "a"))
	second, err := r.Start("b", next)
	must(err)
	if err := r.Frame("a", next, sample); err == nil {
		t.Fatal("accepted retired driver")
	}
	must(r.Frame("b", second, sample))
	must(r.Finish("b", second, nil))
	rows, err := db.List()
	must(err)
	if len(rows) != 3 || rows[0].PilotName != "Борис" || rows[1].Time != 35 || rows[1].RawTime != 25 || rows[2].Status != "restart" {
		t.Fatalf("%+v", rows)
	}
}

func TestNavigatorJoinsAfterDemoStarts(t *testing.T) {
	db, err := history.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := New(db, true)
	if err := r.Presence("a", "Аня", true); err != nil {
		t.Fatal(err)
	}
	id, err := r.Start("a", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Presence("b", "Борис", false); err != nil {
		t.Fatal(err)
	}
	official := 40.0
	if err := r.Finish("a", id, &official); err != nil {
		t.Fatal(err)
	}
	if err := r.Rename("b", "Новое имя"); err != nil {
		t.Fatal(err)
	}
	saved, err := db.Get(id)
	if err != nil || saved.NavigatorName != "Борис" || saved.Navigator != "b" {
		t.Fatal(saved, err)
	}
}
