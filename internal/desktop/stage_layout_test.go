package desktop

import (
	"image"
	"strings"
	"testing"

	"rallycrew/internal/history"
	"rallycrew/internal/roadbook"
)

func TestExpandedStageUsesSpaceForNotesHistoryAndGraph(t *testing.T) {
	s := &Stage{}
	g := roadbook.Group{Commands: []string{strings.Repeat("левый 3 через бугор ", 180)}}
	s.showFull(g)
	narrow := len(s.full)
	s.Key(39)
	s.resize(1500, 960)
	if len(s.full) >= narrow || s.fullRows() != 15 || s.historyRows() != 9 || s.fullPage != 1 {
		t.Fatal("переносы, страницы истории и текста не подстроились под размер окна")
	}
	if strings.Join(s.full, " ") != strings.TrimSpace(g.Commands[0]) {
		t.Fatal("при изменении размера потерялась часть записи")
	}
	b := s.graphRect()
	if b.Dx() != graphWidth+300 || b.Dy() != graphHeight+240 {
		t.Fatalf("область графика: %v", b)
	}
	pair := [2]history.Run{{Points: []history.Point{{Distance: 0}, {Distance: 100, Speed: 25}}}}
	graph := stageBuildGraphAt(pair, b)
	if graph.lines[0][0] != image.Pt(b.Min.X, b.Max.Y) || graph.lines[0][1].X != b.Max.X || graph.distanceX(50) != b.Min.X+b.Dx()/2 {
		t.Fatal("кривая и подписи должны использовать одни и те же реальные границы")
	}
	s.resize(1100, 720)
	if len(s.full) != narrow || s.fullRows() != 10 || s.historyRows() != 6 {
		t.Fatal("возвращение к базовому размеру не восстановило разметку")
	}
}
