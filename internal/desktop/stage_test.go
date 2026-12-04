package desktop

import (
	"image"
	"reflect"
	"strings"
	"testing"

	"rallycrew/internal/history"
	"rallycrew/internal/roadbook"
)

func TestStageCursorFollowsCarAndPreservesManualPosition(t *testing.T) {
	groups := []roadbook.Group{{Distance: 0}, {Distance: 100}, {Distance: 250}}
	c := stageCursor{manual: -1, lead: 1.5}
	if got := c.index(groups, 85, 10); got != 1 {
		t.Fatalf("точная отметка с опережением: %d", got)
	}
	c.step(-1, groups, 85, 10)
	if got := c.index(groups, 300, 10); got != 0 {
		t.Fatalf("ручное листание: %d", got)
	}
	c.manual = -1
	if got := c.index(groups, 300, 10); got != 2 {
		t.Fatalf("возврат к машине: %d", got)
	}
	if got := c.index(nil, 300, 10); got != -1 {
		t.Fatal(got)
	}
}

func TestSpeedPlotSharesDistanceAndSpeedScales(t *testing.T) {
	pair := [2]history.Run{
		{Points: []history.Point{{Distance: 0, Speed: 0}, {Distance: 100, Speed: 20}}},
		{Points: []history.Point{{Distance: 0, Speed: 0}, {Distance: 50, Speed: 10}}},
	}
	g := stageBuildGraph(pair)
	if g.maxSpeed != 80 || g.maxDistance != 100 {
		t.Fatalf("оси графика: %+v", g)
	}
	for i, want := range []image.Point{
		image.Pt(graphLeft+graphWidth, graphTop+graphHeight-147),
		image.Pt(graphLeft+graphWidth/2, graphTop+graphHeight-73),
	} {
		line := g.lines[i]
		if len(line) != 2 || line[0] != image.Pt(graphLeft, graphTop+graphHeight) || line[1] != want {
			t.Fatalf("кривая %d: %v", i, line)
		}
	}
}

func TestFullPacenoteRetainsOrderAcrossPages(t *testing.T) {
	commands := []string{strings.Repeat("левый 4 через гребень ", 70), "неизвестная_команда", "правый 5"}
	s := &Stage{}
	s.showFull(roadbook.Group{Distance: 123, Commands: commands})
	if len(s.full) <= 10 || s.fullPage != 0 {
		t.Fatal("ожидались несколько страниц")
	}
	want := strings.Join(strings.Fields(strings.Join(commands, " ")), " ")
	if strings.Join(s.full, " ") != want {
		t.Fatal("потерян текст при переносе")
	}
	s.Key(39)
	if s.fullPage != 1 {
		t.Fatal("страница не перелистнулась")
	}
	s.Key(27)
	if s.full != nil {
		t.Fatal("клавиша Escape не закрыла полный текст")
	}
}

func TestThreePacenotePhrasesFitLiveAndUpcomingCards(t *testing.T) {
	commands := []string{"100 м — левый 6 через малый гребень", "60 м — малый гребень", "50 м — правый 4 через впадину"}
	for _, card := range []struct{ width, height, largest, smallest int }{{966, 110, 47, 24}, {490, 77, 22, 17}} {
		lines, size, truncated := stageCallLines(commands, card.width, card.height, card.largest, card.smallest)
		if truncated || size < card.smallest || len(lines)*(size+4) > card.height || !reflect.DeepEqual(lines, commands) {
			t.Fatalf("связка на экране: %q, шрифт %d, сокращена %t", lines, size, truncated)
		}
	}
	if dir := stageTurn(commands); dir != 0 {
		t.Fatalf("стрелка в связке с двумя поворотами: %d", dir)
	}
	if dir := stageTurn(commands[:1]); dir != -1 {
		t.Fatal("не показан левый поворот через малый гребень")
	}
	if dir := stageTurn(commands[2:]); dir != 1 {
		t.Fatal("не показан правый поворот через впадину")
	}
}

func TestArrowRequiresUnambiguousTurn(t *testing.T) {
	for _, tc := range []struct {
		commands []string
		want     int
	}{
		{[]string{"Правый 5"}, 1}, {[]string{"шпилька налево"}, -1},
		{[]string{"Правый 5", "в левый 4"}, 0}, {[]string{"unseen_right"}, 0},
		{[]string{"Правый 5 в левый 4"}, 0},
		{[]string{"Правый 4", "длинный"}, 1},
		{[]string{"Через гребень", "левый 3"}, -1},
		{[]string{"Правый 2, не резать"}, 1},
		{[]string{"Левый 4 · очень длинный сужается до 2"}, -1},
		{[]string{"открытая шпилька направо", "выход шире"}, 1},
		{[]string{"правый 4", "неизвестный модификатор"}, 0},
		{[]string{"правый 4", "правый 3"}, 0},
		{[]string{"правый 45 длинный"}, 0},
		{[]string{"не правый 4"}, 0},
	} {
		if got := stageTurn(tc.commands); got != tc.want {
			t.Errorf("%q: %d", tc.commands, got)
		}
	}
}

func TestOfficialTime(t *testing.T) {
	for _, s := range []string{"1:12,345", "72.345"} {
		v, err := stageOfficial(s)
		if err != nil || v == nil || *v != 72.345 {
			t.Fatalf("%s: %v, %v", s, v, err)
		}
	}
	if v, err := stageOfficial(" "); v != nil || err != nil {
		t.Fatal(v, err)
	}
	for _, s := range []string{"1:67", "NaN", "-3", "0", "1:2:3"} {
		if _, err := stageOfficial(s); err == nil {
			t.Fatalf("принято %q", s)
		}
	}
}

func TestResultPairsRespectRouteDirectionStatusAndIdentity(t *testing.T) {
	runs := []history.Run{
		{ID: "1", Route: "A", Direction: "B", Status: "finished"},
		{ID: "2", Route: "A", Direction: "B", Status: "interrupted"},
		{ID: "3", Route: "A", Direction: "X", Status: "finished"},
		{ID: "4", Route: "A", Direction: "B", Status: "finished"},
		{ID: "5", Route: "X", Direction: "B", Status: "finished"},
	}
	if got := stageMatches(runs, runs[0]); !reflect.DeepEqual(got, []int{3}) {
		t.Fatal(got)
	}
}
