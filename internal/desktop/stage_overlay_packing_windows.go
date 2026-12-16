package desktop

import (
	"image"
	"math"
	"time"

	"rallycrew/internal/deskclient"
	"rallycrew/internal/winui"
)

type overlayRibbonPlacement struct {
	bounds           image.Rectangle
	anchor           image.Point
	minGap, idealGap int
}

type overlayRibbonRow struct {
	start, end                    int
	above, below                  int
	itemWidth, minGaps, idealGaps int
}

// Place complete manoeuvres in reading order. Prefer the normal inter-item
// gaps, spend those gaps before wrapping, and keep the focus near the centre
// only to the extent that the following calls still fit.
func packOverlayRibbon(items []stageRibbonItem, focus int, b image.Rectangle, layout string, base float64, scale stageSignScale) []overlayRibbonPlacement {
	return packOverlayItems(items, focus, b, layout, base, scale, false)
}

func packOverlayItems(items []stageRibbonItem, focus int, b image.Rectangle, layout string, base float64, scale stageSignScale, history bool) []overlayRibbonPlacement {
	if b.Empty() || len(items) == 0 {
		return nil
	}
	const lineGap = 9
	var placed []overlayRibbonPlacement
	var rows []overlayRibbonRow
	row := overlayRibbonRow{}
	previousHeight := 0
	for i, item := range items {
		itemLayout := layout
		if history && i == 0 {
			itemLayout = "card"
		}
		box := overlayItemBox(item, itemLayout, base, scale, i == focus, b.Size())
		minGap, idealGap := 4, max(4, int(math.Round(base*0.20)))
		if i > 0 && item.group != items[i-1].group {
			minGap, idealGap = 8, max(8, int(math.Round(base*0.6)))
		}
		if row.end > row.start && row.itemWidth+row.minGaps+minGap+box.Dx() > b.Dx() {
			rows = append(rows, row)
			previousHeight += row.above + row.below + lineGap
			row = overlayRibbonRow{start: i, end: i}
		}
		if i == row.start {
			minGap, idealGap = 0, 0
		}
		above, below := max(row.above, -box.Min.Y), max(row.below, box.Max.Y)
		if i > 0 && (box.Dx() > b.Dx() || previousHeight+above+below > b.Dy()) {
			break
		}
		row.above, row.below, row.end = above, below, i+1
		row.itemWidth += box.Dx()
		row.minGaps += minGap
		row.idealGaps += idealGap
		placed = append(placed, overlayRibbonPlacement{bounds: box, minGap: minGap, idealGap: idealGap})
	}
	if row.end > row.start {
		rows = append(rows, row)
	}
	height := -lineGap
	for _, r := range rows {
		height += r.above + r.below + lineGap
	}
	top := b.Min.Y + (b.Dy()-height)/2
	firstLeft := b.Min.X
	for n, r := range rows {
		room := max(0, min(r.idealGaps-r.minGaps, b.Dx()-r.itemWidth-r.minGaps))
		width := r.itemWidth + r.minGaps + room
		left := 0
		var added, weight int
		for i := r.start; i < r.end; i++ {
			p := &placed[i]
			left += p.minGap
			if r.idealGaps > r.minGaps {
				weight += p.idealGap - p.minGap
				total := room * weight / (r.idealGaps - r.minGaps)
				left += total - added
				added = total
			}
			p.anchor = image.Pt(left-p.bounds.Min.X, top+r.above)
			p.bounds = p.bounds.Add(p.anchor)
			left = p.bounds.Max.X
		}
		offset := firstLeft
		if focus >= r.start && focus < r.end {
			offset = (b.Min.X+b.Max.X)/2 - placed[focus].anchor.X
		}
		if width <= b.Dx() {
			offset = max(b.Min.X, min(offset, b.Max.X-width))
		}
		if n == 0 {
			firstLeft = offset
		}
		for i := r.start; i < r.end; i++ {
			delta := image.Pt(offset, 0)
			placed[i].anchor = placed[i].anchor.Add(delta)
			placed[i].bounds = placed[i].bounds.Add(delta)
		}
		top += r.above + r.below + lineGap
	}
	return placed
}

func (s *Stage) drawOverlayRibbon(p *winui.Canvas, st deskclient.State, idx int, b image.Rectangle, percent int) {
	if b.Empty() || idx < 0 || idx >= len(st.Groups) {
		return
	}
	now := time.Now()
	r := &s.ribbon
	layout := s.readerSettings.iconLayout()
	r.refresh(st, idx, s.readerSettings.Next, s.readerSettings.Limit, layout, now)
	if r.selected < r.lo || r.selected >= r.hi {
		return
	}
	base, scale := stageRibbonSizing(b, percent)
	area := b
	area.Max.Y -= 6 // room for the focus marker
	items, placed, focus, history := r.overlayItems(idx, area, layout, base, scale, !s.readerSettings.HidePrevious)
	if len(placed) == 0 {
		return
	}
	position, moving := r.motion.position(now)
	shift := 0
	if moving {
		// Animate within the free horizontal space, keeping the entire
		// visible set on screen even while advancing to the next call.
		occupied := placed[0].bounds
		for _, v := range placed[1:] {
			occupied = occupied.Union(v.bounds)
		}
		if occupied.Dx() <= area.Dx() {
			shift = max(area.Min.X-occupied.Min.X, min(area.Max.X-occupied.Max.X, int(math.Round((items[focus].x-position)*base))))
		}
		p.Animate()
	}
	p.Clip(b.Min.X, b.Min.Y, b.Dx(), b.Dy(), func() {
		for i, v := range placed {
			item := items[i]
			dim := item.group < idx || item.group > idx && s.readerSettings.Next == "dim"
			itemLayout := layout
			if history && i == 0 {
				itemLayout = "card"
			}
			s.drawPackedItem(p, item, itemLayout, base, scale, i == focus, dim, v.anchor.Add(image.Pt(shift, 0)), area.Size())
		}
		current := placed[focus]
		x := current.anchor.X + shift
		p.Fill(x-18, min(current.bounds.Max.Y+2, b.Max.Y-3), 36, 3, stageRed)
	})
}

func (r *stageRibbonState) overlayItems(idx int, area image.Rectangle, layout string, base float64, scale stageSignScale, showPrevious bool) ([]stageRibbonItem, []overlayRibbonPlacement, int, bool) {
	start := r.selected
	items := r.path.symbols[start:r.hi]
	group := r.path.groups[idx]
	if showPrevious && start == group.focus && group.start > 0 {
		previous := group.start - 1
		candidates := r.path.symbols[previous:r.hi]
		if previous+1 != start {
			candidates = append([]stageRibbonItem{r.path.symbols[previous]}, items...)
		}
		both := packOverlayItems(candidates, 1, area, layout, base, scale, true)
		if len(both) >= 2 && both[0].bounds.In(area) && both[1].bounds.In(area) {
			return candidates, both, 1, true
		}
	}
	placed := packOverlayRibbon(items, 0, area, layout, base, scale)
	// Browsing within a group keeps its adjacent symbol when it fits.
	if start != group.focus && start > r.lo {
		candidates := r.path.symbols[start-1 : r.hi]
		withPrevious := packOverlayRibbon(candidates, 1, area, layout, base, scale)
		if len(withPrevious) == len(placed)+1 && withPrevious[0].bounds.In(area) {
			return candidates, withPrevious, 1, false
		}
	}
	return items, placed, 0, false
}
