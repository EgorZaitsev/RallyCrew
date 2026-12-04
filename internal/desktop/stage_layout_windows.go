package desktop

import "image"

// The minimum client geometry is the baseline. Spacing and controls keep
// their size; the available width and height go to content.
type stageLayout struct{ dx, dy int }

func (l stageLayout) graphRect() image.Rectangle {
	return image.Rect(graphLeft+l.historyExtra(), graphTop, graphLeft+graphWidth+l.dx, graphTop+graphHeight+l.dy)
}

func (l stageLayout) historyExtra() int { return min(180, l.dx/4) }
func (l stageLayout) historyRows() int  { return 6 + l.dy/66 }
func (l stageLayout) fullRows() int     { return 10 + l.dy/42 }

func (s *Stage) resize(w, h int) {
	next := stageLayout{max(0, w-1100), max(0, h-720)}
	if s.stageLayout == next {
		return
	}
	s.stageLayout = next
	if len(s.full) > 0 {
		s.wrapFull()
	}
}
