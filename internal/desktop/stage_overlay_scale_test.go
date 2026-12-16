package desktop

import (
	"image"
	"strings"
	"testing"

	"rallycrew/internal/roadbook"
)

func TestOverlayRibbonKeepsScaleAcrossViewportSizes(t *testing.T) {
	small, large := image.Rect(0, 0, 320, 52), image.Rect(0, 0, 960, 310)
	for _, viewport := range []image.Rectangle{small, large} {
		base, scale := stageRibbonSizing(viewport, 100)
		if base != 69 || scale != 1 {
			t.Fatalf("100%% при %v: %.2f / %.2f", viewport, base, scale)
		}
		bigger, zoom := stageRibbonSizing(viewport, 150)
		if bigger != 1.5*base || zoom != 1.5 {
			t.Fatalf("150%% при %v: %.2f / %.2f", viewport, bigger, zoom)
		}
		a := scale.badge("100", true, 69)
		b := zoom.badge("100", true, 104)
		if b.height != zoom.px(a.height) || b.digitSize != zoom.px(a.digitSize) || b.width != zoom.px(a.width) {
			t.Fatal("цифры/плашка не масштабируются со знаком")
		}
	}
	a, _ := stageRibbonSizing(small, 0)
	b, _ := stageRibbonSizing(large, 0)
	if a >= b {
		t.Fatal("основное окно должно сохранять адаптивную компоновку")
	}
}

func TestOverlayHybridIconsStayFixedAndTextStaysInItsRow(t *testing.T) {
	group := roadbook.Group{Commands: []string{strings.Repeat("левый 3 через бугор ", 7), "правый 5"}, CueUnits: []int{0, 1}}
	for _, bounds := range []image.Rectangle{image.Rect(10, 30, 390, 220), image.Rect(10, 30, 810, 410), image.Rect(10, 30, 56, 49)} {
		for _, compact := range []bool{false, true} {
			rows, truncated := stageHybridRowsAt(group, bounds, compact, 150)
			want := 104
			if compact {
				want = 62
			}
			for i, row := range rows {
				sign := row.signs[0].rect
				if sign.Dx() != want || sign.Dy() != want || !row.clip.In(bounds) || i > 0 && row.clip.Overlaps(rows[i-1].clip) {
					t.Fatalf("у строки %d неверный размер или пересечение: %+v", i, row)
				}
				if !row.textRect.Empty() && (!row.textRect.In(row.clip) || row.textRect.Min.X <= sign.Max.X) {
					t.Fatalf("текст выходит за границы строки: %+v", row)
				}
			}
			if bounds.Dx() < want && (!truncated || len(rows) == 0 || !rows[0].textRect.Empty()) {
				t.Fatal("узкое окно должно отсечь знак и текст на границе строки")
			}
			if bounds.Dx() == 800 && (len(rows) != 2 || truncated || strings.Join(rows[0].lines, " ") != strings.TrimSpace(group.Commands[0])) {
				t.Fatal("широкая область должна показать обе записи и весь перенесённый текст")
			}
		}
	}
}
