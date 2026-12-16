package desktop

import (
	"image"
	"testing"

	"rallycrew/internal/roadbook"
)

func TestRosebankOverlayFitsTwoFullCardsAt175Percent(t *testing.T) {
	first := stageRibbonItem{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "left-6"}, distance: "100"}, width: 1.12}
	second := stageRibbonItem{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "crest"}, distance: "60"}, width: 1.12}
	items := []stageRibbonItem{first, second}
	b := image.Rect(5, 30, 314, 258) // 319×266 overlay from the report
	base, scale := stageRibbonSizing(b, 175)
	placed := packOverlayRibbon(items, 0, b, "card", base, scale)
	if len(placed) != 2 {
		t.Fatalf("expected both cards, got %v", placed)
	}
	if !placed[0].bounds.In(b) || !placed[1].bounds.In(b) || placed[0].bounds.Max.X >= placed[1].bounds.Min.X {
		t.Fatalf("cropped or overlapping cards: %v", placed)
	}
	if placed[0].anchor.X >= (b.Min.X+b.Max.X)/2 || placed[0].bounds.Dx() != 162 || placed[1].bounds.Dx() != 135 {
		t.Fatalf("must shift the first card left and keep its scale: %v", placed)
	}
	manual := packOverlayRibbon(items, 1, b, "card", base, scale)
	if len(manual) != 2 || !manual[0].bounds.In(b) || !manual[1].bounds.In(b) || manual[1].bounds.Dx() != 162 || manual[0].bounds.Dx() != 135 {
		t.Fatalf("manual focus lost a card or changed its scale: %v", manual)
	}
	for _, tt := range []struct{ w, h, visible int }{{930, 266, 2}, {210, 266, 1}, {210, 515, 2}} {
		b = image.Rect(5, 30, tt.w-5, tt.h-8)
		placed = packOverlayRibbon(items, 0, b, "card", base, scale)
		if len(placed) != tt.visible {
			t.Fatalf("%v: got %d cards", tt, len(placed))
		}
		for i, p := range placed {
			if !p.bounds.In(b) || i > 0 && p.bounds.Overlaps(placed[i-1].bounds) {
				t.Fatalf("%v: %v", b, placed)
			}
		}
		if tt.w == 930 && placed[0].anchor.X != (b.Min.X+b.Max.X)/2 {
			t.Fatal("wide overlay lost central focus")
		}
	}
}

func TestOverlayHistoryWithFastCalls(t *testing.T) {
	book := []roadbook.Group{
		{Distance: 0, Commands: []string{"левый 6"}},
		{Distance: 14, Commands: []string{"правый 4", "не резать"}, CueUnits: []int{0}, Symbols: [][]roadbook.Symbol{{{ID: "right-4"}}, {{ID: "no-cut", Role: "modifier"}}}},
		{Distance: 19, Commands: []string{"левый 3"}},
	}
	r := stageRibbonState{path: buildStageRibbon(book)}
	// A single telemetry update crosses two marks. Retain the intermediate
	// manoeuvre, including its modifier, even when previews are disabled.
	r.selected = r.path.groups[2].focus
	r.lo, r.hi = r.path.budgetRange(book, 2, "hide", 1)
	for _, tt := range []struct {
		width         int
		enabled, want bool
	}{{319, true, true}, {175, true, false}, {319, false, false}} {
		b := image.Rect(5, 30, tt.width-5, 252)
		base, scale := stageRibbonSizing(b, 175)
		items, placed, focus, history := r.overlayItems(2, b, "card", base, scale, tt.enabled)
		if history != tt.want || len(placed) != focus+1 || items[focus].group != 2 || !placed[focus].bounds.In(b) {
			t.Fatalf("width=%d focus=%d history=%t placements=%v", tt.width, focus, history, placed)
		}
		if history && (focus != 1 || items[0].ID != "right-4" || items[0].details[0].ID != "no-cut" || !placed[0].bounds.In(b)) {
			t.Fatalf("lost previous call: %+v", items[0])
		}
	}
}

func TestOverlayPackingKeepsReadingOrderAndWholePreviews(t *testing.T) {
	mods := []stageRibbonDetail{{Symbol: roadbook.Symbol{ID: "no-cut"}}, {Symbol: roadbook.Symbol{ID: "very-long"}}, {Symbol: roadbook.Symbol{ID: "opens", Value: "6"}}}
	items := []stageRibbonItem{
		{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "left-3"}}, details: mods, width: 1.12},
		{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "right-4"}, distance: "60"}, width: 1.12},
		{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "water"}}, width: 1.12, group: 1},
		{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "crest"}}, width: 1.12, group: 2},
	}
	for _, layout := range []string{"card", "strip"} {
		for _, width := range []int{160, 245, 319, 420, 890} {
			for _, height := range []int{90, 200, 266, 500} {
				for _, zoom := range []int{50, 100, 175, 200} {
					b := image.Rect(5, 30, width-5, height-10)
					base, scale := stageRibbonSizing(b, zoom)
					placed := packOverlayRibbon(items, 0, b, layout, base, scale)
					if len(placed) == 0 {
						t.Fatal("missing current manoeuvre")
					}
					for i, p := range placed {
						raw := overlayItemBox(items[i], layout, base, scale, i == 0, b.Size())
						if p.bounds != raw.Add(p.anchor) {
							t.Fatalf("inconsistent render bounds %v", p)
						}
						if (i != 0 || raw.Dx() <= b.Dx() && raw.Dy() <= b.Dy()) && !p.bounds.In(b) {
							t.Fatalf("%s %d%% %v, cropped item %d: %v", layout, zoom, b, i, p)
						}
						for j := 0; j < i; j++ {
							prev := placed[j].bounds
							if p.bounds.Overlaps(prev) || p.bounds.Min.X < prev.Max.X && p.bounds.Min.Y < prev.Max.Y {
								t.Fatalf("overlap or reversed reading order in %v: %v", b, placed)
							}
						}
					}
				}
			}
		}
	}
}
