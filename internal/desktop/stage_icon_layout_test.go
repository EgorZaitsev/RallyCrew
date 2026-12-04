package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rallycrew/internal/deskclient"
	"rallycrew/internal/roadbook"
	"rallycrew/internal/room"
)

func TestStageIconLayoutPersistsAndDefaultsToCards(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reader.json")
	if err := os.WriteFile(path, []byte(`{"icons":true,"pack":"wrc"}`), 0600); err != nil {
		t.Fatal(err)
	}
	settings := readStageSettings(path)
	if settings.iconLayout() != "card" || (stageReaderSettings{Layout: "other"}).iconLayout() != "card" {
		t.Fatal("старые профили должны использовать карточки")
	}
	settings.Layout = "strip"
	if err := writeStageSettings(path, settings); err != nil {
		t.Fatal(err)
	}
	got := readStageSettings(path)
	if got.iconLayout() != "strip" || got.iconPack() != "wrc" || got.viewMode() != "icons" {
		t.Fatalf("потеряны настройки %+v", got)
	}
}

func TestStageStripReflowsWithoutLosingSelectedCommand(t *testing.T) {
	book, err := roadbook.Parse(strings.NewReader("2067,3_left/dont_cut/very_long/opens_to_6,4_right\n2400,finish"))
	if err != nil {
		t.Fatal(err)
	}
	st := deskclient.State{Snapshot: room.Snapshot{Groups: book}}
	r := stageRibbonState{}
	now := time.Now()
	r.refresh(st, 0, "dim", 2, "card", now)
	a, b := r.path.symbols[0], r.path.symbols[1]
	if len(a.details) != 3 {
		t.Fatalf("ожидались три уточнения: %+v", a)
	}
	r.selected = 1
	r.refresh(st, 0, "dim", 2, "strip", now)
	first, next := r.path.symbols[0], r.path.symbols[1]
	if r.selected != 1 || r.motion.target != next.x || next.x-first.x <= b.x-a.x {
		t.Fatalf("компоновка или ручной фокус: %+v", r)
	}
	if next.x-0.60 < first.x+first.stripRight()+0.20 {
		t.Fatal("уточнения первой команды перекрывают следующий основной знак")
	}
	if r.hi-r.lo != 2 || len(first.details) != 3 {
		t.Fatal("изменился лимит или потеряны уточнения")
	}
	r.refresh(st, 0, "dim", 2, "card", now)
	if r.selected != 1 || r.path.symbols[1].x != b.x {
		t.Fatal("возвращение к карточкам изменило выбор")
	}
}
