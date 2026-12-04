package history

import (
	"path/filepath"
	"testing"
)

func TestReopenAndUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "экипаж's.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	r := Run{ID: "test'п", PilotName: "Аня", Status: "interrupted", Points: []Point{{10, 4}}}
	if err := s.Save(r); err != nil {
		t.Fatal(err)
	}
	r.Status = "finished"
	r.Time = 45
	r.Source = "official"
	if err := s.Save(r); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].PilotName != "Аня" || len(list[0].Points) != 0 {
		t.Fatalf("%v %v", list, err)
	}
	full, err := s.Get(r.ID)
	if err != nil || full.Time != 45 || len(full.Points) != 1 || full.Points[0].Distance != 10 {
		t.Fatalf("%v %v", full, err)
	}
}

func TestRecoverInterrupted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	run := Run{ID: "checkpoint", Status: "running", Points: []Point{{30, 5}}}
	if err := s.Save(run); err != nil {
		t.Fatal(err)
	}
	live, err := s.Get(run.ID)
	if err != nil || live.Status != "running" {
		t.Fatal(live, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	closed, err := s.Get(run.ID)
	if err != nil || closed.Status != "interrupted" || len(closed.Points) != 1 {
		t.Fatal(closed, err)
	}
}
