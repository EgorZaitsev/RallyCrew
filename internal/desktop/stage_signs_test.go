package desktop

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"rallycrew/internal/roadbook"
)

func TestRibbonCentersManoeuvreAndRetainsEverySymbol(t *testing.T) {
	groups := []roadbook.Group{
		{Commands: []string{"100 м — левый 6 через гребень", "50 м — правый 4, внимание"}, Signs: []string{"left-6", "right-4"}, Symbols: [][]roadbook.Symbol{
			{{ID: "distance", Value: "100"}, {ID: "left-6"}, {ID: "crest", Role: "modifier"}}, {{ID: "distance", Value: "50"}, {ID: "caution", Role: "modifier"}, {ID: "right-4"}},
		}},
		{Commands: []string{"неизвестный_X"}, Symbols: [][]roadbook.Symbol{{{ID: "../bad", Value: "подпись"}}}},
	}
	path := buildStageRibbon(groups)
	if path.groups[0].focus != 0 || path.symbols[0].ID != "left-6" {
		t.Fatalf("центр: %+v", path.groups[0])
	}
	var ids []string
	for _, s := range path.symbols {
		ids = append(ids, s.ID)
	}
	want := []string{"left-6", "right-4", "unknown"}
	if !reflect.DeepEqual(ids, want) || path.symbols[0].distance != "100" || path.symbols[1].distance != "50" || path.symbols[2].Value != "" {
		t.Fatalf("лента: %+v", path.symbols)
	}
	if path.symbols[0].details[0].ID != "crest" || path.symbols[1].details[0].ID != "caution" {
		t.Fatal("знаки уточнений должны остаться внутри основной команды")
	}
	gap := path.symbols[2].x - path.symbols[1].x
	if gap <= path.symbols[1].x-path.symbols[0].x {
		t.Fatal("нет интервала между отметками")
	}
}

func TestRibbonOldHostAndLongSequences(t *testing.T) {
	first := roadbook.Group{Commands: []string{"100 м — правый 4, не резать", "???", "не резать"}, Signs: []string{"right-4", "", "no-cut"}, Extras: [][]string{{"no-cut"}}}
	old := roadbook.Group{Commands: []string{"левый 3"}}
	path := buildStageRibbon([]roadbook.Group{first, old})
	if len(path.symbols) != 4 || path.symbols[0].distance != "100" || path.symbols[0].details[0].ID != "no-cut" || path.symbols[1].ID != "unknown" || path.symbols[3].ID != "left-3" {
		t.Fatalf("совместимость: %+v", path.symbols)
	}
	for i := 0; i < 53; i++ {
		first.Commands = append(first.Commands, "??")
	}
	path = buildStageRibbon([]roadbook.Group{first, old})
	lo, hi := path.rangeFor(0, "hide")
	if lo != 0 || hi != path.groups[0].end || hi-lo < 53 {
		t.Fatal("длинная запись не доступна целиком")
	}
	_, visible := path.rangeFor(0, "color")
	if visible != len(path.symbols) {
		t.Fatal("полноцветный режим потерял следующую отметку")
	}
}

func TestRibbonKeepsStandaloneDistanceSeparateFromGrade(t *testing.T) {
	g := roadbook.Group{Commands: []string{"70 м", "левый 3, сужается до 2"}, Symbols: [][]roadbook.Symbol{
		{{ID: "distance", Value: "70"}}, {{ID: "left-3"}, {ID: "tightens", Value: "2", Role: "modifier"}},
	}}
	path := buildStageRibbon([]roadbook.Group{g})
	a, b, c := path.symbols[0], path.symbols[1], path.symbols[1].details[0]
	if a.ID != "distance" || a.distance != "70" || b.distance != "" || c.distance != "" || c.Value != "2" || path.groups[0].focus != 1 {
		t.Fatalf("%+v", path)
	}
}
func TestRibbonAnimationAdvancesSmoothlyWithoutRestartingOnPackets(t *testing.T) {
	now := time.Unix(1, 0)
	var motion stageRibbonMotion
	motion.goTo(2, now, false)
	motion.goTo(6, now, true)
	a, _ := motion.position(now)
	b, active := motion.position(now.Add(100 * time.Millisecond))
	motion.goTo(6, now.Add(100*time.Millisecond), true)
	c, _ := motion.position(now.Add(200 * time.Millisecond))
	end, activeEnd := motion.position(now.Add(time.Second))
	if !(a == 2 && a < b && b < c && c < end && end == 6 && active && !activeEnd) {
		t.Fatalf("фазы: %v %v %v %v", a, b, c, end)
	}
}
func TestStageDimmedSignsKeepAlphaAndCurrentSignInColor(t *testing.T) {
	sign := (&stageSpriteCache{}).get("rallycrew", "left-6")
	if sign.color == nil || sign.gray == nil || sign.color == sign.gray {
		t.Fatal("цветной и серый варианты недоступны")
	}
	hasColor := false
	for i := 0; i < len(sign.gray.Pix); i += 4 {
		c, g := sign.color.Pix[i:i+4], sign.gray.Pix[i:i+4]
		if c[0] != c[1] || c[1] != c[2] {
			hasColor = true
		}
		if g[0] != g[1] || g[1] != g[2] || g[3] != c[3] {
			t.Fatal("оттенки серого исказили значок")
		}
	}
	if !hasColor {
		t.Fatal("значок текущей записи потерял цвет")
	}
}

func TestReaderSettingsPersistAllUpcomingModes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "RallyCrew", "reader.json")
	if got := readStageSettings(p); got.Icons || got.Next != "dim" {
		t.Fatalf("по умолчанию: %+v", got)
	}
	for _, mode := range []string{"hide", "dim", "color"} {
		want := stageReaderSettings{Icons: true, Next: mode}
		if err := writeStageSettings(p, want); err != nil {
			t.Fatal(err)
		}
		if got := readStageSettings(p); got != want {
			t.Fatalf("настройки после перезапуска: %+v", got)
		}
	}
}

func TestDistanceBadgeIsCompactRoundedAndKeepsUnitSecondary(t *testing.T) {
	badge := stageBadgeFor("100", true, 132)
	if badge.height > 28 || badge.height < 22 || badge.width > 76 || badge.unitSize >= badge.digitSize {
		t.Fatalf("плашка 100 м: %+v", badge)
	}
	grade := stageBadgeFor("3", false, 65)
	if grade.unitWidth != 0 || grade.height > 20 {
		t.Fatalf("степень поворота: %+v", grade)
	}
	for _, skin := range stageBadgeSkins {
		b := skin.Bounds()
		if skin.RGBAAt(0, 0).A != 0 || skin.RGBAAt(b.Dx()/2, b.Dy()/2).A != 255 {
			t.Fatal("нет прозрачного скругления")
		}
		center := skin.RGBAAt(b.Dx()/2, b.Dy()/2)
		if center.R > 70 || center.G > 70 || center.B > 70 {
			t.Fatalf("слишком яркий фон: %v", center)
		}
	}
}
