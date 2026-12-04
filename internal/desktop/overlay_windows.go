package desktop

import (
	"fmt"
	"image"

	"rallycrew/internal/roadbook"
	"rallycrew/internal/winui"
)

const overlayWidth, overlayHeight = 800, 264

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
	window, err := s.w.OpenOverlayAt(overlayWidth, overlayHeight, s.drawOverlay, saved, func(bounds winui.OverlayBounds) {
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
	p.Text(736, y+4, 326, 25, 16, stageFont, 500, stageMuted, hint)
}

func (s *Stage) drawOverlay(p *winui.Canvas) {
	// The main window stops painting when minimized. Read the client's latest
	// snapshot on the overlay's timer so the call tracks the car independently.
	st, online := s.c.State()
	st = s.readerState(st)
	p.Fill(0, 0, overlayWidth, overlayHeight, stageBG)
	p.Fill(0, 0, 4, overlayHeight, stageRed)
	if !s.overlay.pinned {
		defer func() {
			for _, inset := range []int{8, 14} {
				p.Line(overlayWidth-inset-4, overlayHeight-4, overlayWidth-4, overlayHeight-inset-4, 2, stageMuted)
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
	p.Text(16, 8, 355, 26, 18, stageDisplay, 700, stageIvory, label)
	status := stageStatus(st.Attempt.Status)
	if !online {
		status = "Связь потеряна"
	} else if st.Attempt.Paused {
		status = "Пауза"
	} else if st.Attempt.Status == "running" && !st.Members[st.Pilot].Signal {
		status = "Ожидаем телеметрию"
	}
	p.Text(440, 9, 345, 26, 17, stageFont, 500, stageMuted, fmt.Sprintf("%s   ·   %.0f м", status, sample.Distance))
	if idx < 0 {
		p.Text(16, 54, overlayWidth-32, 90, 34, stageDisplay, 650, stageIvory, "Стенограмма не загружена")
		return
	}
	if s.readerSettings.viewMode() == "icons" {
		s.drawRibbon(p, st, idx, image.Rect(16, 36, overlayWidth-16, overlayHeight-12), false)
		return
	}
	next := s.nextCalls(st.Groups, idx)
	bottom := 142
	if len(next) == 0 {
		bottom = overlayHeight - 14
	}
	s.drawOverlayCall(p, st.Groups[idx], image.Rect(16, 36, overlayWidth-16, bottom), false, false)
	if len(next) == 0 {
		return
	}
	dim := s.readerSettings.Next == "dim"
	ink := uint32(stageIvory)
	if dim {
		ink = stageDimInk
	}
	for i, g := range next {
		x := 16 + i*393
		p.Fill(x, 151, 375, 1, stageLine)
		p.Text(x, 157, 375, 25, 16, stageMono, 600, ink, fmt.Sprintf("ДАЛЬШЕ   %.0f м", g.Distance))
		s.drawOverlayCall(p, g, image.Rect(x, 183, x+375, overlayHeight-10), true, dim)
	}
}
func (s *Stage) drawOverlayCall(p *winui.Canvas, g roadbook.Group, b image.Rectangle, next, dim bool) {
	if s.readerSettings.viewMode() == "hybrid" {
		s.drawStageHybrid(p, g, b, next, dim)
		return
	}
	size, minSize := 48, 24
	ink := uint32(stageIvory)
	if next {
		size, minSize = 26, 17
	}
	if dim {
		ink = stageDimInk
	}
	lines, fontSize, _ := stageCallLines(g.Commands, b.Dx(), b.Dy(), size, minSize)
	for i, line := range lines {
		p.Text(b.Min.X, b.Min.Y+i*(fontSize+4), b.Dx(), fontSize+4, fontSize, stageFont, 650, ink, line)
	}
}
