package desktop

import "rallycrew/internal/winui"

var stagePacks = []struct{ id, title string }{
	{"rallycrew", "RallyCrew"}, {"wrc", "WRC"}, {"dirt", "DiRT"}, {"rbr", "RBR"},
}

func (s stageReaderSettings) iconPack() string {
	switch s.Pack {
	case "wrc", "dirt", "rbr":
		return s.Pack
	}
	return "rallycrew"
}

func (s *Stage) packPicker(p *winui.Canvas) {
	const y, w, h = 79, 183, 35
	x := 879 + s.dx
	selected := s.readerSettings.iconPack()
	title := "RallyCrew"
	for _, choice := range stagePacks {
		if choice.id == selected {
			title = choice.title
		}
	}
	s.readerChoice(p, x, y, w, h, "Набор · "+title+" ▾", s.packMenu, func() { s.packMenu = !s.packMenu })
	if !s.packMenu {
		return
	}
	// Clicks outside the picker dismiss it without changing the car cursor.
	s.hits = s.hits[:0]
	s.hit(0, 0, 1100+s.dx, 720+s.dy, func() { s.packMenu = false })
	p.Fill(x-2, y+h, w+4, len(stagePacks)*36+4, stageLine)
	for i, choice := range stagePacks {
		s.readerChoice(p, x, y+h+2+i*36, w, 36, choice.title, choice.id == selected, func() {
			s.readerSettings.Pack = choice.id
			s.packMenu = false
			s.saveReaderSettings()
		})
	}
}
