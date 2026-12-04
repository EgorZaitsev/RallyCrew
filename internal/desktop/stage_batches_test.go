package desktop

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"rallycrew/internal/deskclient"
	"rallycrew/internal/roadbook"
	"rallycrew/internal/room"
)

func TestStageBatchNavigationKeepsOriginalBook(t *testing.T) {
	groups, err := roadbook.Parse(strings.NewReader("3,100,6_left/over_small_crest/60/small_crest/50,4_right/over_dip\n300,finish"))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(groups)
	s := &Stage{state: deskclient.State{Snapshot: room.Snapshot{Groups: groups}}, cursor: stageCursor{manual: -1}, settingsPath: filepath.Join(t.TempDir(), "reader.json")}
	s.setBatchLimit(2)
	first := s.readerState(s.state)
	if len(first.Groups) != 3 || len(first.Groups[0].Commands) != 2 || len(first.Groups[1].Commands) != 1 {
		t.Fatalf("группы %+v", first.Groups)
	}
	duplicate := s.state
	data, _ := json.Marshal(groups)
	duplicate.Groups = nil
	if err := json.Unmarshal(data, &duplicate.Groups); err != nil {
		t.Fatal(err)
	}
	other := s.readerState(duplicate)
	if &first.Groups[0] != &other.Groups[0] {
		t.Fatal("перестроена та же книга на следующем пакете")
	}
	s.step(1)
	if s.cursor.manual != 1 {
		t.Fatal("листается исходная книга")
	}
	s.showSource(first.Groups[1])
	if !reflect.DeepEqual(s.full, groups[0].Commands) {
		t.Fatalf("полная заметка %v", s.full)
	}
	s.setBatchLimit(1)
	if s.cursor.manual != -1 || len(s.full) != 0 {
		t.Fatal("смена размера не вернула к машине")
	}
	after, _ := json.Marshal(s.state.Groups)
	if string(before) != string(after) {
		t.Fatal("изменена исходная книга")
	}
}

func TestStageRibbonUsesTotalBudgetAndKeepsWarningSymbols(t *testing.T) {
	g := []roadbook.Group{
		{Distance: 0, Commands: []string{"прошлая"}, CueUnits: []int{0}, CueStarts: []float64{0}},
		{Distance: 50, Commands: []string{"текущая"}, CueUnits: []int{0}, CueStarts: []float64{50}},
		{Distance: 100, Commands: []string{"левый 3", "не резать", "правый 5"}, CueUnits: []int{0, 2}, CueStarts: []float64{100, 100, 130},
			Symbols: [][]roadbook.Symbol{{{ID: "left-3"}}, {{ID: "no-cut", Role: "modifier"}}, {{ID: "right-5"}}}},
	}
	p := buildStageRibbon(g)
	lo, hi := p.budgetRange(g, 1, "dim", 2)
	if lo != p.groups[1].start || hi-lo != 2 || p.symbols[hi-1].details[0].ID != "no-cut" {
		t.Fatalf("срезаны предупреждения или показано более 2 команд: %v", p.symbols[lo:hi])
	}
	for _, mode := range []string{"hide", "dim", "color"} {
		lo, hi = p.budgetRange(g, 1, mode, 1)
		if lo != p.groups[1].start || hi != p.groups[1].end {
			t.Fatalf("при лимите 1 видна лишняя команда в %s", mode)
		}
	}
}

func TestLegacyReaderJSONDefaultsToTwoAndKeepsExplicitWholeNote(t *testing.T) {
	file := filepath.Join(t.TempDir(), "reader.json")
	if err := os.WriteFile(file, []byte(`{"icons":true,"next":"color"}`), 0600); err != nil {
		t.Fatal(err)
	}
	st := readStageSettings(file)
	if st.Limit != 2 || !st.Icons || st.Next != "color" {
		t.Fatalf("старые настройки %+v", st)
	}
	st.Limit = 0
	if err := writeStageSettings(file, st); err != nil {
		t.Fatal(err)
	}
	if readStageSettings(file).Limit != 0 {
		t.Fatal("потерялся выбор всей связки")
	}
}

func TestHybridModeMigratesOldPreferenceAndPairsRussianWarningsWithSigns(t *testing.T) {
	if got := (stageReaderSettings{Icons: true}).viewMode(); got != "icons" {
		t.Fatal(got)
	}
	if got := (stageReaderSettings{}).viewMode(); got != "text" {
		t.Fatal(got)
	}
	if got := (stageReaderSettings{Icons: true, Mode: "hybrid"}).viewMode(); got != "hybrid" {
		t.Fatal(got)
	}
	book, err := roadbook.Parse(strings.NewReader("3,100,6_left/over_small_crest/60/small_crest/50,4_right/over_dip/dont_cut"))
	if err != nil {
		t.Fatal(err)
	}
	rows, truncated := stageHybridRows(book[0], image.Rect(62, 202, 1040, 447), false)
	if truncated || len(rows) != 3 {
		t.Fatalf("гибридная связка %d %v", len(rows), truncated)
	}
	for i, row := range rows {
		if strings.Join(row.lines, " ") != book[0].Commands[i] || len(row.signs) == 0 || row.textRect.Min.X <= row.signs[0].rect.Max.X {
			t.Fatalf("фраза %d: %+v", i, row)
		}
	}
	if len(rows[2].signs) != 1 || rows[2].signs[0].id != "right-4" || !strings.Contains(strings.Join(rows[2].lines, " "), "не резать") {
		t.Fatal("гибрид должен показывать одну стрелку и полностью читать предупреждение")
	}
}

func TestOverflowKeepsNoCutAndCautionVisible(t *testing.T) {
	details := []stageRibbonDetail{{Symbol: roadbook.Symbol{ID: "long"}}, {Symbol: roadbook.Symbol{ID: "rocks-inside"}}, {Symbol: roadbook.Symbol{ID: "logs-outside"}}, {Symbol: roadbook.Symbol{ID: "opens"}}, {Symbol: roadbook.Symbol{ID: "no-cut"}}, {Symbol: roadbook.Symbol{ID: "caution"}}}
	shown, extra := stageVisibleDetails(details)
	if extra != 3 || len(shown) != 3 || shown[1].ID != "no-cut" || shown[2].ID != "caution" {
		t.Fatalf("видимые уточнения %v и ещё %d", shown, extra)
	}
}
