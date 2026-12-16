package desktop

import (
	"image"
	"strings"

	"rallycrew/internal/roadbook"
	"rallycrew/internal/winui"
)

type stageHybridSign struct {
	id   string
	rect image.Rectangle
}
type stageHybridRow struct {
	signs    []stageHybridSign
	lines    []string
	textRect image.Rectangle
	clip     image.Rectangle
	size     int
}

// Each line keeps the spoken phrase and its illustrations together. Allow
// the text most of the width even when a phrase has many modifiers.
func stageHybridRows(g roadbook.Group, b image.Rectangle, compact bool) ([]stageHybridRow, bool) {
	return stageHybridRowsAt(g, b, compact, 0)
}

func stageHybridRowsAt(g roadbook.Group, b image.Rectangle, compact bool, overlayPercent int) ([]stageHybridRow, bool) {
	if b.Empty() {
		return nil, len(g.Commands) > 0
	}
	minRow, largest, smallest, maxIcon := 33, 36, 19, 83
	overlayIcon := 69
	if compact {
		minRow, largest, smallest, maxIcon = 24, 22, 15, 41
		overlayIcon = 41
	}
	gutter := 15
	if overlayPercent > 0 {
		scale := stageSignScale(float64(overlayPercent) / 100)
		maxIcon = scale.px(overlayIcon)
		minRow = max(minRow, maxIcon+scale.px(4))
		gutter = scale.px(gutter)
	}
	starts := stageUnitStarts(g)
	count := min(len(starts), max(1, b.Dy()/minRow))
	rows := make([]stageHybridRow, 0, count)
	truncated := count < len(starts)
	for i, first := range starts[:count] {
		end := len(g.Commands)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		phrase := strings.Join(g.Commands[first:end], " · ")
		top, bottom := b.Min.Y+i*b.Dy()/count, b.Min.Y+(i+1)*b.Dy()/count
		center := (top + bottom) / 2
		row := stageHybridRow{clip: image.Rect(b.Min.X, top, b.Max.X, bottom)}
		x := b.Min.X
		base := max(1, min(maxIcon, bottom-top-4))
		if overlayPercent > 0 {
			base = maxIcon
		}
		item := stageUnit(g, first, end)
		rect := image.Rect(x, center-base/2, x+base, center-base/2+base)
		row.signs = append(row.signs, stageHybridSign{id: item.ID, rect: rect})
		row.textRect = image.Rectangle{Min: image.Pt(rect.Max.X+gutter, top+1), Max: image.Pt(b.Max.X, bottom-1)}.Intersect(row.clip)
		clipped := true
		if !row.textRect.Empty() {
			row.lines, row.size, clipped = stageCallLines([]string{phrase}, row.textRect.Dx(), row.textRect.Dy(), largest, smallest)
		}
		rows = append(rows, row)
		truncated = truncated || clipped
	}
	return rows, truncated
}

func (s *Stage) drawStageHybrid(p *winui.Canvas, g roadbook.Group, b image.Rectangle, compact, dim bool) bool {
	rows, truncated := stageHybridRows(g, b, compact)
	s.paintHybridRows(p, rows, dim)
	return truncated
}

func (s *Stage) drawOverlayHybrid(p *winui.Canvas, g roadbook.Group, b image.Rectangle, next, dim bool, percent int) bool {
	if percent <= 0 {
		percent = 100
	}
	rows, truncated := stageHybridRowsAt(g, b, next, percent)
	s.paintHybridRows(p, rows, dim)
	return truncated
}

func (s *Stage) paintHybridRows(p *winui.Canvas, rows []stageHybridRow, dim bool) {
	ink := uint32(stageIvory)
	if dim {
		ink = stageDimInk
	}
	for _, row := range rows {
		b := row.clip
		p.Clip(b.Min.X, b.Min.Y, b.Dx(), b.Dy(), func() {
			for _, sign := range row.signs {
				r := sign.rect
				img := s.sprite(sign.id).color
				if dim {
					img = s.sprite(sign.id).gray
				}
				if img != nil {
					p.Image(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), img)
				}
			}
			r := row.textRect
			y := r.Min.Y + (r.Dy()-len(row.lines)*(row.size+4))/2
			for _, line := range row.lines {
				p.Text(r.Min.X, y, r.Dx(), row.size+5, row.size, stageFont, 600, ink, line)
				y += row.size + 4
			}
		})
	}
}
