package desktop

import (
	"fmt"
	"image"
	"math"
	"strconv"

	"rallycrew/internal/winui"
)

type overlayPackedGlyph struct {
	detail stageRibbonDetail
	edge   int
	bounds image.Rectangle // ink and badge bounds, relative to this glyph's centre
	center image.Point     // relative to the primary manoeuvre
	more   bool
}

type overlayPackedItem struct {
	box     image.Rectangle
	edge    int
	card    bool
	details []overlayPackedGlyph
	omitted int
}

func overlayCentered(w, h int) image.Rectangle {
	return image.Rect(-w/2, -h/2, w-w/2, h-h/2)
}

// Match drawStripSign, including an attached distance above an icon, a grade
// below it, and a stand-alone distance with no invisible pictogram footprint.
func overlayGlyphBounds(d stageRibbonDetail, edge int, scale stageSignScale) image.Rectangle {
	var b image.Rectangle
	if d.ID != "distance" {
		b = overlayCentered(edge, edge)
	}
	if d.distance != "" {
		badge := scale.badge(d.distance, true, edge)
		bb := overlayCentered(badge.width, badge.height)
		if d.ID != "distance" {
			bb = bb.Add(image.Pt(0, -edge/2-scale.px(4)-bb.Max.Y))
		}
		b = b.Union(bb)
	}
	if d.Value != "" && d.ID != "distance" {
		badge := scale.badge(d.Value, d.ID == "continues", edge)
		bb := overlayCentered(badge.width, badge.height)
		b = b.Union(bb.Add(image.Pt(0, edge/2+scale.px(2)-bb.Min.Y)))
	}
	return b
}

// Fill complete rows from top left. All icons in one row share a centreline.
// The tallest combined top and bottom badges determine that row's height.
func overlayDetailRows(glyphs []overlayPackedGlyph, width, height, gap int) []overlayPackedGlyph {
	var placed []overlayPackedGlyph
	y := 0
	for len(glyphs) > 0 && y < height {
		x, top, bottom := 0, 0, 0
		start := len(placed)
		for len(glyphs) > 0 {
			g := glyphs[0]
			nextTop, nextBottom := min(top, g.bounds.Min.Y), max(bottom, g.bounds.Max.Y)
			if x+g.bounds.Dx() > width || y+nextBottom-nextTop > height {
				break
			}
			top, bottom = nextTop, nextBottom
			g.center.X = x - g.bounds.Min.X
			x += g.bounds.Dx() + gap
			placed = append(placed, g)
			glyphs = glyphs[1:]
		}
		if start == len(placed) {
			break
		}
		for i := start; i < len(placed); i++ {
			placed[i].center.Y = y - top
		}
		y += bottom - top + gap
	}
	return placed
}

func (result *overlayPackedItem) addGlyphs(glyphs []overlayPackedGlyph, origin image.Point) {
	for _, g := range glyphs {
		g.center = g.center.Add(origin)
		result.box = result.box.Union(g.bounds.Add(g.center))
		result.details = append(result.details, g)
	}
}

func overlayStripLayout(primary overlayPackedItem, details []overlayPackedGlyph, available image.Point, base float64, gap int) overlayPackedItem {
	result := primary
	if len(details) == 0 {
		return result
	}
	oneRow := -gap
	for _, d := range details {
		oneRow += d.bounds.Dx() + gap
	}
	// When there is room, leave the regular breathing space after the sign.
	// Spend just the inter-glyph gap on it before moving any warnings below.
	rightLimit := available.X + primary.box.Min.X
	right := max(primary.box.Max.X+gap, min(int(math.Round(0.65*base)), rightLimit-oneRow))
	beside := overlayDetailRows(details, rightLimit-right, min(available.Y, primary.box.Dy()), gap)
	if len(beside) > 0 {
		var grid image.Rectangle
		for _, g := range beside {
			grid = grid.Union(g.bounds.Add(g.center))
		}
		// In the usual single-row strip align pictogram centres. Multiple
		// qualifier rows occupy the height already used by the main sign.
		top := -beside[0].center.Y
		if beside[0].center.Y != beside[len(beside)-1].center.Y {
			top = (primary.box.Min.Y + primary.box.Max.Y - grid.Dy()) / 2
		}
		top = max(primary.box.Min.Y, min(top, primary.box.Max.Y-grid.Dy()))
		result.addGlyphs(beside, image.Pt(right, top))
	}
	y := result.box.Max.Y + gap
	below := overlayDetailRows(details[len(beside):], available.X, available.Y-(y-result.box.Min.Y), gap)
	result.addGlyphs(below, image.Pt(primary.box.Min.X, y))
	return result
}

func measureOverlayItem(item stageRibbonItem, layout string, base float64, scale stageSignScale, focused bool, available image.Point) overlayPackedItem {
	if scale <= 0 || base <= 0 || available.X <= 0 || available.Y <= 0 {
		return overlayPackedItem{}
	}
	edge := max(1, int(math.Round(base)))
	step := item.stripStep() * base
	size := max(1, int(step*0.88))
	gap := max(1, int(math.Round(step))-size)
	if layout != "strip" {
		width := item.width
		if width <= 0 {
			width = 1.12
		}
		if focused {
			width *= 1.2
		}
		cardEdge := max(1, int(math.Round(base*width)))
		frame := overlayCentered(cardEdge, cardEdge*125/100)
		if frame.Dx() <= available.X && frame.Dy() <= available.Y {
			return overlayPackedItem{edge: cardEdge, box: frame, card: true}
		}
		// Only the surrounding frame and padding are expendable. Keep the
		// pictogram sizes of drawRibbonItem when placing its contents freely.
		edge = max(1, cardEdge*65/100)
		if item.ID == "distance" && len(item.details) == 0 {
			edge = cardEdge
		}
		n := max(1, min(4, len(item.details)))
		gap = max(scale.px(2), cardEdge/45)
		size = max(1, min(max(scale.px(16), edge*36/100), (cardEdge-scale.px(14)-gap*(n-1))/n))
		base = float64(edge)
	} else if focused {
		edge = max(1, int(math.Round(base*1.18)))
	}
	primary := overlayPackedItem{edge: edge, box: overlayGlyphBounds(item.stageRibbonDetail, edge, scale)}
	if len(item.details) == 0 {
		return primary
	}
	glyphs := make([]overlayPackedGlyph, 0, len(item.details))
	for _, d := range item.details {
		glyphs = append(glyphs, overlayPackedGlyph{detail: d, edge: size, bounds: overlayGlyphBounds(d, size, scale)})
	}
	result := overlayStripLayout(primary, glyphs, available, base, gap)
	if len(result.details) == len(glyphs) {
		return result
	}

	// If not all qualifiers fit, prioritise warnings and show the omitted
	// count in the next available slot. Input order is kept within each tier.
	prioritised := make([]overlayPackedGlyph, 0, len(glyphs)+1)
	font := scale.px(13)
	labelWidth := (1+len(strconv.Itoa(len(glyphs))))*font*2/3 + scale.px(5)
	for priority := 0; priority <= 2; priority++ {
		if priority == 2 {
			prioritised = append(prioritised, overlayPackedGlyph{more: true, bounds: overlayCentered(labelWidth, font+scale.px(4))})
		}
		for _, g := range glyphs {
			if stageDetailPriority(g.detail.ID) == priority {
				prioritised = append(prioritised, g)
			}
		}
	}
	result = overlayStripLayout(primary, prioritised, available, base, gap)
	result.omitted = len(glyphs)
	for _, g := range result.details {
		if !g.more {
			result.omitted--
		}
	}
	if result.omitted == 0 {
		// Different badge heights can make the reordered sequence fit in
		// its entirety. Do not retain a "+0" slot in the measured ink.
		complete := primary
		for _, g := range result.details {
			if !g.more {
				complete.box = complete.box.Union(g.bounds.Add(g.center))
				complete.details = append(complete.details, g)
			}
		}
		return complete
	}
	return result
}

func overlayItemBox(item stageRibbonItem, layout string, base float64, scale stageSignScale, focused bool, available image.Point) image.Rectangle {
	return measureOverlayItem(item, layout, base, scale, focused, available).box
}

func (s *Stage) drawPackedItem(p *winui.Canvas, item stageRibbonItem, layout string, base float64, scale stageSignScale, focused, dim bool, anchor image.Point, available image.Point) {
	plan := measureOverlayItem(item, layout, base, scale, focused, available)
	b := plan.box.Add(anchor)
	p.Clip(b.Min.X, b.Min.Y, b.Dx(), b.Dy(), func() {
		if plan.card {
			s.drawRibbonItem(p, item, anchor.X, anchor.Y, plan.edge, dim, scale)
			return
		}
		s.drawStripSign(p, item.stageRibbonDetail, anchor.X, anchor.Y, plan.edge, false, dim, scale)
		for _, g := range plan.details {
			c := anchor.Add(g.center)
			if g.more {
				r := g.bounds.Add(c)
				p.Text(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), scale.px(13), stageMono, 600, stageMuted, fmt.Sprintf("+%d", plan.omitted))
			} else {
				s.drawStripSign(p, g.detail, c.X, c.Y, g.edge, true, dim, scale)
			}
		}
	})
}
