package desktop

import (
	"fmt"
	"image"

	"rallycrew/internal/roadbook"
	"rallycrew/internal/winui"
)

const defaultOverlayWidth, defaultOverlayHeight = 640, 211

type stageOverlay struct {
	window  *winui.Overlay
	opacity int
	pinned  bool
}

func (s *Stage) closeOverlay() {
	s.overlay.window.Close()
	s.overlay.window = nil
	s.overlay.pinned = false
}
func (s *Stage) openOverlay() {
	o := &s.overlay
	var saved winui.OverlayBounds
	if s.readerSettings.Overlay != nil {
		saved = *s.readerSettings.Overlay
	}
	window, err := s.w.OpenOverlayAt(defaultOverlayWidth, defaultOverlayHeight, s.drawOverlay, saved, func(bounds winui.OverlayBounds) {
		s.readerSettings.Overlay = &bounds
		s.saveReaderSettings()
	})
	if err != nil {
		s.w.Message("Поверх окон", err.Error())
		return
	}
	o.window = window
	if o.opacity == 0 {
		o.opacity = 85
	}
	s.overlayOpacity(o.opacity)
}
func (s *Stage) overlayOpacity(value int) {
	if err := s.overlay.window.SetOpacity(value); err != nil {
		s.w.Message("Непрозрачность оверлея", err.Error())
		return
	}
	s.overlay.opacity = value
}
func (s *Stage) drawOverlayControls(p *winui.Canvas) {
	_, height := p.Size()
	const h = 31
	y := height - 66
	o := &s.overlay
	if !o.window.Open() {
		s.button(p, 38, y, 190, h, "Поверх окон", false, true, s.openOverlay)
		return
	}
	s.button(p, 38, y, 177, h, "Закрыть оверлей", false, true, s.closeOverlay)
	s.readerChoice(p, 843+s.dx, 560+s.dy, 219, 31, "Предыдущая карточка", !s.readerSettings.HidePrevious, func() {
		s.readerSettings.HidePrevious = !s.readerSettings.HidePrevious
		s.saveReaderSettings()
	})
	p.Text(231, y+4, 174, 24, 16, stageFont, 500, stageMuted, fmt.Sprintf("Непрозрачность %d%%", o.opacity))
	s.button(p, 416, y, 46, h, "−", false, o.opacity > 35, func() { s.overlayOpacity(max(35, o.opacity-10)) })
	s.button(p, 469, y, 46, h, "+", false, o.opacity < 100, func() { s.overlayOpacity(min(100, o.opacity+10)) })
	title, hint := "Закрепить", "Тяните за край для изменения размера"
	if o.pinned {
		title, hint = "Разблокировать", "Клики проходят в нижнее окно"
	}
	s.button(p, 531, y, 186, h, title, false, true, func() {
		if err := o.window.SetPinned(!o.pinned); err != nil {
			s.w.Message("Поверх окон", err.Error())
			return
		}
		o.pinned = !o.pinned
	})
	if s.readerSettings.viewMode() == "text" {
		p.Text(736, y+4, 326, 25, 16, stageFont, 500, stageMuted, hint)
		return
	}
	scale := s.readerSettings.overlayScale()
	p.Text(736, y+4, 207, 25, 16, stageFont, 500, stageMuted, fmt.Sprintf("Размер значков %d%%", scale))
	s.button(p, 952, y, 48, h, "−", false, scale > minOverlayScale, func() { s.setOverlayScale(scale - overlayScaleStep) })
	s.button(p, 1010, y, 52, h, "+", false, scale < maxOverlayScale, func() { s.setOverlayScale(scale + overlayScaleStep) })
}

func (s *Stage) drawOverlay(p *winui.Canvas) {
	// The main window stops painting when minimized. Read the client's latest
	// snapshot on the overlay's timer so the call tracks the car independently.
	st, online := s.c.State()
	st = s.readerState(st)
	w, h := p.Size()
	p.Fill(0, 0, w, h, stageBG)
	p.Fill(0, 0, 3, h, stageRed)
	if !s.overlay.pinned {
		defer func() {
			for _, inset := range []int{8, 14} {
				p.Line(w-inset-4, h-4, w-4, h-inset-4, 2, stageMuted)
			}
		}()
	}
	cur := s.cursor
	if st.Attempt.ID != s.state.Attempt.ID || st.Route != s.state.Route || st.Direction != s.state.Direction {
		cur.manual = -1
	}
	sample := st.Attempt.Sample
	idx := cur.index(st.Groups, sample.Distance, sample.Speed)
	label := "У МАШИНЫ"
	if cur.manual >= 0 {
		label = "РУЧНОЕ ЛИСТАНИЕ"
	}
	if idx >= 0 {
		label += fmt.Sprintf("    /    %.0f м", st.Groups[idx].Distance)
	}
	status := stageStatus(st.Attempt.Status)
	if !online {
		status = "Связь потеряна"
	} else if st.Attempt.Paused {
		status = "Пауза"
	} else if st.Attempt.Status == "running" && !st.Members[st.Pilot].Signal {
		status = "Ожидаем телеметрию"
	}
	body := image.Rect(10, 4, w-10, h-8)
	if h >= 132 {
		body.Min.Y = 30
		labelW := w - 24
		if w >= 460 {
			labelW = w/2 - 12
			p.Text(w/2+8, 7, w/2-20, 20, 14, stageFont, 500, stageMuted, fmt.Sprintf("%s   ·   %.0f м", status, sample.Distance))
		}
		p.Text(12, 6, labelW, 21, 14, stageDisplay, 700, stageIvory, label)
	}
	if idx < 0 {
		p.Text(body.Min.X, body.Min.Y, body.Dx(), body.Dy(), 24, stageDisplay, 650, stageIvory, "Стенограмма не загружена")
		return
	}
	if s.readerSettings.viewMode() == "icons" {
		body.Min.X, body.Max.X = 5, w-5
		s.drawOverlayRibbon(p, st, idx, body, s.readerSettings.overlayScale())
		return
	}
	if idx > 0 && !s.readerSettings.HidePrevious {
		previous := st.Groups[idx-1]
		units := stageUnitStarts(previous)
		if len(units) > 0 {
			item := stageUnit(previous, units[len(units)-1], len(previous.Commands))
			base, scale := stageRibbonSizing(body, s.readerSettings.overlayScale())
			box := overlayItemBox(item, "card", base, scale, false, body.Size())
			card, rest := overlayHistoryRegions(body, box.Size())
			if !card.Empty() {
				s.drawPackedItem(p, item, "card", base, scale, false, true, card.Min.Sub(box.Min), body.Size())
				body = rest
			}
		}
	}
	next := s.nextCalls(st.Groups, idx)
	current, previews := overlayTextRegions(body, len(next))
	s.drawOverlayCall(p, st.Groups[idx], current, false, false)
	dim := s.readerSettings.Next == "dim"
	ink := uint32(stageIvory)
	if dim {
		ink = stageDimInk
	}
	for i, r := range previews {
		g := next[i]
		p.Fill(r.Min.X, r.Min.Y, r.Dx(), 1, stageLine)
		p.Text(r.Min.X, r.Min.Y+3, r.Dx(), 20, 14, stageMono, 600, ink, fmt.Sprintf("ДАЛЬШЕ   %.0f м", g.Distance))
		r.Min.Y += 23
		s.drawOverlayCall(p, g, r, true, dim)
	}
}

// Keep a readable column or row for the current text even at high icon zoom.
func overlayHistoryRegions(body image.Rectangle, size image.Point) (card, rest image.Rectangle) {
	rest = body
	const gap = 8
	switch {
	case size.Y <= body.Dy() && body.Dx()-size.X-gap >= 154:
		card.Min = image.Pt(body.Min.X, body.Min.Y+(body.Dy()-size.Y)/2)
		rest.Min.X += size.X + gap
	case size.X <= body.Dx() && body.Dy()-size.Y-gap >= 92:
		card.Min = image.Pt(body.Min.X+(body.Dx()-size.X)/2, body.Min.Y)
		rest.Min.Y += size.Y + gap
	default:
		return card, rest
	}
	card.Max = card.Min.Add(size)
	return card, rest
}

// Use columns on wide panels and stack the previews in a narrow, tall panel.
// In a shallow panel reserve the available space for the current instruction.
func overlayTextRegions(body image.Rectangle, count int) (image.Rectangle, []image.Rectangle) {
	if count == 0 || body.Dy() < 124 {
		return body, nil
	}
	const gap = 6
	columns := count
	if body.Dx() < 380 {
		columns = 1
	}
	rows := (count + columns - 1) / columns
	current := body
	current.Max.Y = body.Min.Y + body.Dy()*55/100
	rowHeight := (body.Max.Y - current.Max.Y) / rows
	if rowHeight < 49 {
		// A narrow panel has enough space for one full-width preview.
		count = 1
		rowHeight = body.Max.Y - current.Max.Y
	}
	var previews []image.Rectangle
	for i := 0; i < count; i++ {
		col, row := i%columns, i/columns
		x := body.Min.X + col*(body.Dx()+gap)/columns
		right := body.Min.X + (col+1)*(body.Dx()+gap)/columns - gap
		y := current.Max.Y + row*rowHeight
		previews = append(previews, image.Rect(x, y+gap, right, y+rowHeight))
	}
	return current, previews
}
func (s *Stage) drawOverlayCall(p *winui.Canvas, g roadbook.Group, b image.Rectangle, next, dim bool) {
	if s.readerSettings.viewMode() == "hybrid" {
		s.drawOverlayHybrid(p, g, b, next, dim, s.readerSettings.overlayScale())
		return
	}
	size, minSize := 38, 18
	ink := uint32(stageIvory)
	if next {
		size, minSize = 21, 14
	}
	if dim {
		ink = stageDimInk
	}
	lines, fontSize, _ := stageCallLines(g.Commands, b.Dx(), b.Dy(), size, minSize)
	for i, line := range lines {
		p.Text(b.Min.X, b.Min.Y+i*(fontSize+4), b.Dx(), fontSize+4, fontSize, stageFont, 650, ink, line)
	}
}
