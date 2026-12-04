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
	size     int
}

// Each line keeps the spoken phrase and its illustrations together. Allow
// the text most of the width even when a phrase has many modifiers.
func stageHybridRows(g roadbook.Group, b image.Rectangle, compact bool) ([]stageHybridRow, bool) {
	minRow, largest, smallest, maxIcon := 33, 36, 19, 83
	if compact {
		minRow, largest, smallest, maxIcon = 24, 22, 15, 41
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
		row := stageHybridRow{}
		x := b.Min.X
		base := min(maxIcon, bottom-top-4)
		item := stageUnit(g, first, end)
		rect := image.Rect(x, center-base/2, x+base, center-base/2+base)
		row.signs = append(row.signs, stageHybridSign{id: item.ID, rect: rect})
		x = rect.Max.X + 8
		row.textRect = image.Rect(x+7, top+1, b.Max.X, bottom-1)
		var clipped bool
		row.lines, row.size, clipped = stageCallLines([]string{phrase}, row.textRect.Dx(), row.textRect.Dy(), largest, smallest)
		rows = append(rows, row)
		truncated = truncated || clipped
	}
	return rows, truncated
}

func (s *Stage) drawStageHybrid(p *winui.Canvas, g roadbook.Group, b image.Rectangle, compact, dim bool) bool {
	rows, truncated := stageHybridRows(g, b, compact)
	ink := uint32(stageIvory)
	if dim {
		ink = stageDimInk
	}
	p.Clip(b.Min.X, b.Min.Y, b.Dx(), b.Dy(), func() {
		for _, row := range rows {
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
		}
	})
	return truncated
}
