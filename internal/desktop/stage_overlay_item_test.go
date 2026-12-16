package desktop

import (
	"image"
	"testing"

	"rallycrew/internal/roadbook"
)

func TestOverlayPackedItemMeasuresPrimaryAndBadges(t *testing.T) {
	item := stageRibbonItem{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "left-3"}, distance: "100"}, width: 1.12}
	for _, tc := range []struct {
		focus       bool
		card, strip int
	}{{false, 77, 69}, {true, 93, 81}} {
		b := overlayItemBox(item, "card", 69, 1, tc.focus, image.Pt(500, 300))
		if b.Dx() != tc.card || b.Dy() != tc.card*125/100 || !image.Pt(0, 0).In(b) {
			t.Fatalf("карточка %+v: %v", tc, b)
		}
		b = overlayItemBox(item, "strip", 69, 1, tc.focus, image.Pt(30, 20))
		if b.Dx() != tc.strip || b.Min.Y != -tc.strip/2-22 {
			t.Fatalf("основной знак потерял размер или плашку %+v: %v", tc, b)
		}
	}
	item.ID, item.distance = "distance", "150"
	b := overlayItemBox(item, "strip", 69, 1, false, image.Pt(100, 100))
	badge := (stageSignScale(1)).badge("150", true, 69)
	if b.Size() != image.Pt(badge.width, badge.height) {
		t.Fatalf("отдельная дистанция получила лишний квадрат: %v", b)
	}
}

func TestPackedStripWrapsWholeQualifiersAtFixedSizeAndRetainsDangers(t *testing.T) {
	item := stageRibbonItem{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "right-4"}}, width: 1.12}
	for _, id := range []string{"long", "very-long", "tightens", "opens", "no-cut", "caution"} {
		d := stageRibbonDetail{Symbol: roadbook.Symbol{ID: id}}
		if id == "opens" {
			d.Value = "6"
		}
		item.details = append(item.details, d)
	}
	wide := measureOverlayItem(item, "strip", 69, 1, true, image.Pt(700, 160))
	room := image.Pt(135, 170)
	narrow := measureOverlayItem(item, "strip", 69, 1, true, room)
	if len(narrow.details) != len(item.details) || narrow.box.Dx() > room.X || narrow.box.Dy() > room.Y {
		t.Fatalf("утеряны уточнения или превышены размеры: %+v", narrow)
	}
	wrapped := false
	for i, d := range narrow.details {
		if d.center.Y != narrow.details[0].center.Y {
			wrapped = true
		}
		if d.edge != wide.details[i].edge || d.detail.ID != item.details[i].ID || !d.bounds.Add(d.center).In(narrow.box) {
			t.Fatalf("изменились размер, порядок или полные границы: %+v", d)
		}
		for _, other := range narrow.details[:i] {
			if d.bounds.Add(d.center).Overlaps(other.bounds.Add(other.center)) {
				t.Fatal("перекрываются плашки уточнений")
			}
		}
	}
	if !wrapped {
		t.Fatal("уточнения не перенеслись на следующую строку")
	}
	short := measureOverlayItem(item, "strip", 69, 1, true, image.Pt(145, 82))
	found := map[string]bool{}
	for _, d := range short.details {
		found[d.detail.ID] = true
	}
	if !found["no-cut"] || !found["caution"] || short.edge != wide.edge || short.omitted == 0 {
		t.Fatalf("при нехватке места пропали предупреждения: %+v", short)
	}
}

func TestPackedCardDropsFrameBeforeCroppingManoeuvre(t *testing.T) {
	item := stageRibbonItem{stageRibbonDetail: stageRibbonDetail{Symbol: roadbook.Symbol{ID: "left-3"}}, width: 1.12, details: []stageRibbonDetail{{Symbol: roadbook.Symbol{ID: "no-cut"}}}}
	full := measureOverlayItem(item, "card", 120.75, 1.75, true, image.Pt(309, 228))
	if !full.card || full.box.Dx() != 162 {
		t.Fatalf("карточка должна сохраниться: %+v", full)
	}
	available := image.Pt(150, 145)
	small := measureOverlayItem(item, "card", 120.75, 1.75, true, available)
	if small.card || small.edge != full.edge*65/100 || len(small.details) != 1 || small.details[0].detail.ID != "no-cut" || small.box.Dx() > available.X || small.box.Dy() > available.Y {
		t.Fatalf("основной знак и предупреждение должны помещаться без рамки: %+v", small)
	}
}
