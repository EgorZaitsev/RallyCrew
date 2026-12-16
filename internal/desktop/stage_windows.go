package desktop

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"rallycrew/internal/deskclient"
	"rallycrew/internal/roadbook"
	"rallycrew/internal/winui"
)

const (
	stageBG      = 0x171916
	stagePanel   = 0x252722
	stageLine    = 0x42443D
	stageIvory   = 0xF5EFDF
	stageMuted   = 0xB8B8A9
	stageDimInk  = 0xB6B6B6
	stageRed     = 0xF94227
	stageAmber   = 0xF3BA71
	stageGreen   = 0xAED9A1
	stageFont    = "Segoe UI"
	stageDisplay = "Bahnschrift"
	stageMono    = "Consolas"
)

type stageHit struct {
	x, y, w, h int
	act        func()
}

type Stage struct {
	stageLayout
	ctx            context.Context
	w              *winui.Window
	c              *deskclient.Client
	leave          func()
	view           string
	online, busy   bool
	state          deskclient.State
	cursor         stageCursor
	hits           []stageHit
	done           chan func()
	notice         string
	until          time.Time
	results        stageResults
	full           []string
	fullCommands   []string
	fullAt         string
	fullPage       int
	readerSettings stageReaderSettings
	settingsPath   string
	overlay        stageOverlay
	ribbon         stageRibbonState
	batchCache     stageBatchCache
	sprites        stageSpriteCache
	packMenu       bool
}

func NewStage(ctx context.Context, w *winui.Window, c *deskclient.Client, leave func()) *Stage {
	path := stageSettingsPath()
	settings := readStageSettings(path)
	return &Stage{ctx: ctx, w: w, c: c, leave: leave, view: "room", cursor: stageCursor{manual: -1, lead: settings.Lead}, done: make(chan func(), 1), readerSettings: settings, settingsPath: path}
}

func (s *Stage) notify(text string) { s.notice, s.until = text, time.Now().Add(5*time.Second) }

// All state used by painting and hit-testing belongs to the window thread.
func (s *Stage) work(task func(context.Context) (func(), error)) {
	if s.busy {
		return
	}
	s.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
		defer cancel()
		complete, err := task(ctx)
		select {
		case <-s.ctx.Done():
		case s.done <- func() {
			s.busy = false
			if err != nil {
				s.w.Message("RallyCrew", err.Error())
				return
			}
			if complete != nil {
				complete()
			}
		}:
		}
	}()
}

func (s *Stage) hit(x, y, w, h int, act func()) { s.hits = append(s.hits, stageHit{x, y, w, h, act}) }

func (s *Stage) button(p *winui.Canvas, x, y, w, h int, label string, primary, enabled bool, act func()) {
	bg, fg := uint32(stagePanel), uint32(stageIvory)
	if primary {
		bg, fg = stageRed, stageBG
	}
	if !enabled {
		bg, fg = 0x232520, 0x838579
	} else if p.Hot(x, y, w, h) {
		if primary {
			bg = 0xFF6B4E
		} else {
			bg = 0x363930
		}
	}
	p.Fill(x, y, w, h, bg)
	if !primary {
		p.Fill(x, y+h-1, w, 1, stageLine)
	}
	p.Text(x+12, y+(h-23)/2, w-18, 23, 16, stageFont, 600, fg, label)
	if enabled {
		s.hit(x, y, w, h, act)
	}
}

func (s *Stage) Draw(p *winui.Canvas) {
	s.resize(p.Size())
	select {
	case f := <-s.done:
		f()
	default:
	}
	next, online := s.c.State()
	previous := s.state
	if next.Pilot != "" {
		if (s.cursor.manual >= 0 || len(s.full) > 0) && (next.Attempt.ID != previous.Attempt.ID || next.Route != previous.Route || next.Direction != previous.Direction || !reflect.DeepEqual(next.Groups, previous.Groups)) {
			s.cursor.manual = -1
			s.full = nil
		}
		if previous.Attempt.Status != "running" && next.Attempt.Status == "running" && s.view == "room" {
			s.view = "reader"
		}
		s.state = next
	}
	s.online = online
	s.hits = s.hits[:0]
	p.Fill(0, 0, 1100+s.dx, 720+s.dy, stageBG)
	p.Fill(0, 0, 1100+s.dx, 4, stageRed)
	p.Text(38, 18, 187, 42, 30, stageDisplay, 700, stageIvory, "RALLYCREW")
	tabs := []struct {
		id, title string
		x, width  int
	}{{"room", "Комната", 259, 94}, {"reader", "Стенограмма", 365, 136}, {"results", "Результаты", 508, 122}}
	for _, tab := range tabs {
		color := uint32(stageMuted)
		if s.view == tab.id {
			color = stageIvory
			p.Fill(tab.x, 60, tab.width-12, 3, stageRed)
		}
		p.Text(tab.x, 28, tab.width, 26, 17, stageFont, 600, color, tab.title)
		id := tab.id
		if !s.busy {
			p.Hot(tab.x-3, 10, tab.width, 54)
			s.hit(tab.x-3, 10, tab.width, 54, func() {
				s.full = nil
				s.view = id
				if id == "results" {
					s.loadResults()
				}
			})
		}
	}
	status, color := "В комнате", uint32(stageGreen)
	if !online {
		status, color = "Переподключение", stageAmber
	}
	if s.state.Demo && online {
		status = "Демокомната"
	}
	p.Fill(790+s.dx, 36, 7, 7, color)
	p.Text(807+s.dx, 27, 172, 26, 16, stageFont, 500, stageMuted, status)
	s.button(p, 980+s.dx, 18, 82, 38, "Выйти", false, true, func() {
		if s.w.Confirm("Выйти из комнаты?", "Вернуться в главное меню RallyCrew?") {
			s.closeOverlay()
			s.leave()
		}
	})
	p.Fill(38, 64, 1024+s.dx, 1, stageLine)
	if len(s.full) > 0 {
		s.drawFull(p)
		return
	}
	switch s.view {
	case "results":
		s.drawResults(p)
	case "reader":
		s.drawReader(p)
	default:
		s.drawRoom(p)
	}
	if s.busy || time.Now().Before(s.until) {
		note := s.notice
		if s.busy {
			note = "Запрос к комнате…"
		}
		p.Fill(38, 687+s.dy, 1024+s.dx, 27, stagePanel)
		p.Text(50, 689+s.dy, 1004+s.dx, 22, 15, stageFont, 600, stageIvory, note)
	}
}

func (s *Stage) Click(x, y int) {
	for i := len(s.hits) - 1; i >= 0; i-- {
		r := s.hits[i]
		if x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h {
			r.act()
			return
		}
	}
}

func (s *Stage) Key(v int) {
	if s.packMenu {
		if v == 27 {
			s.packMenu = false
		}
		return
	}
	if len(s.full) > 0 {
		switch v {
		case 27:
			s.full = nil
		case 37:
			s.fullPage = max(0, s.fullPage-1)
		case 39:
			s.fullPage = min((len(s.full)-1)/s.fullRows(), s.fullPage+1)
		}
		return
	}
	if s.view != "reader" {
		return
	}
	switch v {
	case 37:
		s.step(-1)
	case 39:
		s.step(1)
	case 36:
		s.followCar()
	case 33:
		if s.readerSettings.viewMode() == "icons" {
			s.moveRibbon(-1)
		}
	case 34:
		if s.readerSettings.viewMode() == "icons" {
			s.moveRibbon(1)
		}
	}
}

func (s *Stage) followCar() {
	s.cursor.manual = -1
	r := &s.ribbon
	if r.index >= 0 && r.index < len(r.path.groups) {
		r.selected = r.path.groups[r.index].focus
	}
}

func (s *Stage) step(n int) {
	sample := s.state.Attempt.Sample
	s.cursor.step(n, s.readerState(s.state).Groups, sample.Distance, sample.Speed)
}

func stageStatus(status string) string {
	switch status {
	case "running":
		return "На дистанции"
	case "finished":
		return "Финиш"
	case "interrupted":
		return "Прервана"
	case "restart":
		return "Рестарт"
	}
	return "Ожидает старта"
}

func (s *Stage) command(action, name string, official *float64, after func()) {
	a := s.state.Attempt.ID
	pilot := s.state.Pilot
	s.work(func(ctx context.Context) (func(), error) {
		return after, s.c.Action(ctx, action, a, pilot, name, official)
	})
}

func (s *Stage) finish() {
	// Keep the observed attempt identity across native modal message loops.
	id, pilot := s.state.Attempt.ID, s.state.Pilot
	label := "Телеметрия " + stageClock(s.state.Attempt.Sample.Time) + ". Оставьте поле пустым или введите итог DR2 со штрафом (например, 1:12,345)."
	raw := ""
	for {
		value, ok := s.w.Input("Время на финише", label, raw)
		if !ok {
			return
		}
		official, err := stageOfficial(value)
		if err != nil {
			raw = value
			s.w.Message("Время на финише", err.Error())
			continue
		}
		s.work(func(ctx context.Context) (func(), error) {
			err := s.c.Action(ctx, "finish", id, pilot, "", official)
			return func() { s.view = "results"; s.loadResultsFor(id) }, err
		})
		return
	}
}

func (s *Stage) upload() {
	path, ok := s.w.ChooseFile()
	if !ok {
		return
	}
	defaultName := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	name, ok := s.w.Input("Выбор участка", "Название спецучастка", defaultName)
	if !ok {
		return
	}
	initial := s.state.Direction
	if initial == "" {
		initial = "Прямое"
	}
	way, ok := s.w.Input("Выбор участка", "Направление движения", initial)
	if !ok {
		return
	}
	s.work(func(ctx context.Context) (func(), error) {
		return func() { s.notify("Стенограмма загружена.") }, s.c.Book(ctx, name, way, path)
	})
}

func (s *Stage) copyInvite() {
	if err := s.w.Copy(s.state.Invite); err != nil {
		s.w.Message("Приглашение", s.state.Invite)
		return
	}
	s.notify("Приглашение скопировано.")
}

func (s *Stage) drawRoom(p *winui.Canvas) {
	st := s.state
	p.Text(38, 88, 740, 58, 47, stageDisplay, 700, stageIvory, "Комната экипажа")
	s.button(p, 832+s.dx, 96, 230, 41, "Копировать приглашение", false, st.Invite != "", s.copyInvite)
	for i, id := range []string{"a", "b"} {
		m := st.Members[id]
		x := 38 + (520+s.dx/2)*i
		p.Fill(x, 164, 504+s.dx/2, 167+s.dy/3, stagePanel)
		role := "ШТУРМАН"
		bar := uint32(stageIvory)
		if st.Pilot == id {
			role = "ПИЛОТ"
			bar = stageRed
		}
		if id == s.c.Seat {
			role += "   /   ВЫ"
		}
		p.Fill(x, 164, 5, 167+s.dy/3, bar)
		p.Text(x+22, 179+s.dy/12, 450+s.dx/2, 24, 15, stageDisplay, 700, bar, role)
		name := m.Name
		if name == "" {
			name = "Ожидаем участника"
		}
		p.Text(x+22, 207+s.dy/12, 460+s.dx/2, 44, 31, stageFont, 650, stageIvory, name)
		statuses := []string{"Вне комнаты", "EXE отключён", "Нет телеметрии"}
		if m.Online {
			statuses[0] = "В комнате"
		}
		if m.Sender {
			statuses[1] = "EXE подключён"
		}
		if m.Signal {
			statuses[2] = "Есть телеметрия"
		}
		p.Text(x+22, 261+s.dy/6, 468+s.dx/2, 26, 16, stageFont, 450, stageMuted, strings.Join(statuses, "   ·   "))
		if s.c.Seat == id {
			p.Text(x+22, 294+s.dy/3, 170, 23, 15, stageFont, 600, stageIvory, "Изменить имя")
			if s.online && !s.busy {
				p.Hot(x+10, 284+s.dy/3, 172, 45)
				s.hit(x+10, 284+s.dy/3, 172, 45, func() {
					if n, ok := s.w.Input("Экипаж", "Ваше имя", m.Name); ok {
						s.command("name", n, nil, nil)
					}
				})
			}
		}
		if msg := st.SourceErrors[id]; msg != "" {
			errorX := x + 22
			if s.c.Seat == id {
				errorX += 158
			}
			p.Text(errorX, 295+s.dy/3, x+492+s.dx/2-errorX, 25, 15, stageFont, 500, stageAmber, "Ошибка UDP · подробнее")
			p.Hot(errorX, 290+s.dy/3, x+492+s.dx/2-errorX, 40)
			s.hit(errorX, 290+s.dy/3, x+492+s.dx/2-errorX, 40, func() { s.w.Message("Источник UDP", msg) })
		}
	}
	track := st.Route
	if track == "" {
		track = "Выберите спецучасток"
	}
	p.Text(38, 361+s.dy/2, 645+s.dx, 23, 15, stageDisplay, 600, stageMuted, "СПЕЦУЧАСТОК")
	p.Text(38, 387+s.dy/2, 815+s.dx, 59, 39, stageFont, 650, stageIvory, track)
	subtitle := "Хост загружает текстовую стенограмму ZTMZ."
	if len(st.Groups) > 0 {
		subtitle = fmt.Sprintf("%s   /   Отметок в стенограмме: %d", st.Direction, len(st.Groups))
	}
	p.Text(39, 452+s.dy/2, 650+s.dx, 27, 18, stageFont, 450, stageMuted, subtitle)
	live := st.Attempt.Status == "running"
	available := s.online && !s.busy
	if s.c.Seat == "a" {
		s.button(p, 835+s.dx, 433+s.dy/2, 227, 42, "Загрузить .pacenote", false, available && !live, s.upload)
	}
	p.Fill(38, 511+s.dy, 1024+s.dx, 1, stageLine)
	p.Text(38, 531+s.dy, 500, 33, 23, stageFont, 650, stageIvory, stageStatus(st.Attempt.Status))
	s.attemptButtons(p, 38, 577+s.dy)
	next := "a"
	if st.Pilot == "a" {
		next = "b"
	}
	if !live {
		caption := "Сменить роли"
		if st.Swap[st.Pilot] || st.Swap[next] {
			caption = "Подтвердить смену"
		}
		s.button(p, 806+s.dx, 577+s.dy, 256, 43, caption, false, available && st.Members[next].Sender && !st.Swap[s.c.Seat], func() { s.command("swap", "", nil, nil) })
		if st.Swap[s.c.Seat] {
			p.Text(650+s.dx, 631+s.dy, 410, 26, 16, stageFont, 400, stageAmber, "Ожидаем подтверждения напарника.")
		} else if !st.Members[next].Sender {
			p.Text(550+s.dx, 631+s.dy, 512, 26, 16, stageFont, 400, stageMuted, "Для смены ролей напарник подключает свой EXE.")
		}
	}
}

func (s *Stage) attemptButtons(p *winui.Canvas, x, y int) {
	st := s.state
	available := s.online && !s.busy
	pilot := s.c.Seat == st.Pilot
	if st.Attempt.Status != "running" {
		s.button(p, x, y, 185, 43, "Старт попытки", true, available && pilot && st.Members[s.c.Seat].Sender && len(st.Groups) > 0, func() { s.command("start", "", nil, func() { s.view = "reader" }) })
		return
	}
	s.button(p, x, y, 140, 43, "Финиш", true, available && pilot, s.finish)
	s.button(p, x+154, y, 144, 43, "Прервать", false, available && (pilot || s.c.Seat == "a"), func() {
		id := s.state.Attempt.ID
		if s.w.Confirm("Прервать попытку?", "Попытка останется в истории без финишного времени.") && id == s.state.Attempt.ID {
			s.command("abort", "", nil, nil)
		}
	})
	if st.Demo {
		s.button(p, x+312, y, 140, 43, "Рестарт", false, available && pilot, func() { s.command("restart", "", nil, nil) })
	}
}

func (s *Stage) drawReader(p *winui.Canvas) {
	st := s.readerState(s.state)
	sample := st.Attempt.Sample
	idx := s.cursor.index(st.Groups, sample.Distance, sample.Speed)
	track := st.Route
	if track == "" {
		track = "Спецучасток"
	}
	p.Text(38, 84, 354+s.dx/2, 44, 31, stageDisplay, 650, stageIvory, track)
	if st.Direction != "" {
		p.Text(398+s.dx/2, 92, 191+s.dx/2, 24, 16, stageFont, 400, stageMuted, st.Direction+" направление")
	}
	p.Text(38, 126, 120, 25, 16, stageFont, 500, stageMuted, "Команд за раз")
	for _, choice := range []struct {
		n, x, width int
		title       string
	}{
		{1, 160, 40, "1"}, {2, 204, 40, "2"}, {3, 248, 40, "3"}, {0, 292, 130, "Вся связка"},
	} {
		s.readerChoice(p, choice.x, 119, choice.width, 33, choice.title, s.readerSettings.Limit == choice.n, func() { s.setBatchLimit(choice.n) })
	}
	note := stageStatus(st.Attempt.Status)
	color := uint32(stageMuted)
	if !s.online {
		note = "Связь потеряна · позиция сохранена"
		color = stageAmber
	} else if st.Attempt.Paused {
		note = "Пауза"
		color = stageAmber
	} else if st.Attempt.Status == "running" && !st.Members[st.Pilot].Signal {
		note = "Ожидаем телеметрию"
		color = stageAmber
	}
	p.Text(592+s.dx, 86, 281, 28, 17, stageFont, 550, color, note)
	p.Text(508+s.dx, 126, 150, 25, 16, stageFont, 500, stageMuted, "Следующие записи")
	for _, choice := range []struct {
		id, title string
		x, width  int
	}{
		{"hide", "Скрыть", 665, 90}, {"dim", "Приглушить", 761, 132}, {"color", "Как текущая", 899, 163},
	} {
		s.readerChoice(p, choice.x+s.dx, 119, choice.width, 33, choice.title, s.readerSettings.Next == choice.id, func() {
			s.readerSettings.Next = choice.id
			s.saveReaderSettings()
		})
	}
	if s.readerSettings.viewMode() == "icons" && idx >= 0 {
		p.Fill(38, 161, 1024+s.dx, 324+s.dy, stagePanel)
		p.Fill(38, 161, 6, 324+s.dy, stageRed)
		s.drawRibbon(p, st, idx, image.Rect(45, 170, 1055+s.dx, 427+s.dy), true)
		r := &s.ribbon
		lo, hi := r.lo, r.hi
		s.button(p, 62, 431+s.dy, 154, 40, "Полный текст", false, r.selected >= lo && r.selected < hi, func() { s.showSource(st.Groups[r.path.symbols[r.selected].group]) })
		p.Text(278, 441+s.dy, 124, 26, 16, stageFont, 500, stageMuted, "Компоновка")
		for i, layout := range []struct{ id, label string }{{"card", "Карточка"}, {"strip", "Лента"}} {
			s.readerChoice(p, 400+111*i, 431+s.dy, 105, 40, layout.label, s.readerSettings.iconLayout() == layout.id, func() {
				s.readerSettings.Layout = layout.id
				s.saveReaderSettings()
			})
		}
		s.button(p, 875+s.dx, 431+s.dy, 66, 40, "‹", false, r.selected > lo, func() { s.moveRibbon(-1) })
		s.button(p, 952+s.dx, 431+s.dy, 66, 40, "›", false, r.selected+1 < hi, func() { s.moveRibbon(1) })
	} else {
		s.drawTextReader(p, st, idx)
	}
	for _, choice := range []struct {
		id, title string
		x, width  int
	}{
		{"text", "Текст", 425, 75}, {"icons", "Значки", 504, 98}, {"hybrid", "Текст + значки", 606, 136},
	} {
		s.readerChoice(p, choice.x+s.dx/2, 496+s.dy, choice.width, 39, choice.title, s.readerSettings.viewMode() == choice.id, func() { s.setReaderMode(choice.id) })
	}
	s.readerControls(p, st, idx)
	s.drawOverlayControls(p)
	s.packPicker(p)
}

func (s *Stage) drawTextReader(p *winui.Canvas, st deskclient.State, idx int) {
	next := s.nextCalls(st.Groups, idx)
	cardBottom := 350 + s.dy*2/3
	if len(next) == 0 {
		cardBottom = 485 + s.dy
	}
	p.Fill(38, 161, 1024+s.dx, cardBottom-161, stagePanel)
	p.Fill(38, 161, 6, cardBottom-161, stageRed)
	label := "У МАШИНЫ"
	if s.cursor.manual >= 0 {
		label = "РУЧНОЕ ЛИСТАНИЕ"
	}
	p.Text(62, 178, 370, 23, 15, stageDisplay, 700, stageMuted, label)
	if idx < 0 {
		p.Text(62, 223, 962+s.dx, 70, 37, stageFont, 650, stageIvory, "Стенограмма не загружена")
	} else {
		g := st.Groups[idx]
		p.Text(802+s.dx, 178, 240, 23, 17, stageMono, 600, stageIvory, fmt.Sprintf("ОТМЕТКА   %.0f м", g.Distance))
		var truncated bool
		if s.readerSettings.viewMode() == "hybrid" {
			truncated = s.drawStageHybrid(p, g, image.Rect(62, 202, 1040+s.dx, cardBottom-37), false, false)
		} else {
			left := 62
			if dir := stageTurn(g.Commands); dir != 0 {
				origin := 83
				if dir < 0 {
					origin = 115
				}
				p.Line(origin, 276, origin, 250, 6, stageRed)
				p.Line(origin, 250, origin+dir*27, 224, 6, stageRed)
				p.Line(origin+dir*27, 224, origin+dir*27, 244, 6, stageRed)
				p.Line(origin+dir*27, 224, origin+dir*8, 224, 6, stageRed)
				left = 145
			}
			lines, size, clipped := stageCallLines(g.Commands, 1028+s.dx-left, cardBottom-240, 47, 24)
			truncated = clipped
			for i, line := range lines {
				p.Text(left, 204+i*(size+4), 1036+s.dx-left, size+4, size, stageDisplay, 700, stageIvory, line)
			}
		}
		gap := g.Distance - st.Attempt.Sample.Distance
		where := "На отметке"
		if gap >= 0.5 {
			where = fmt.Sprintf("До отметки %.0f м", gap)
		} else if gap <= -0.5 {
			where = fmt.Sprintf("Отметка пройдена на %.0f м", -gap)
		}
		p.Text(62, cardBottom-33, 620, 24, 16, stageFont, 400, stageMuted, where)
		if truncated || len(s.sourceGroup(g).Commands) > len(g.Commands) {
			p.Text(848+s.dx, cardBottom-33, 195, 24, 16, stageFont, 500, stageIvory, "Полный текст →")
		}
		p.Hot(45, 161, 1017+s.dx, cardBottom-161)
		s.hit(45, 161, 1017+s.dx, cardBottom-161, func() { s.showSource(g) })
	}
	if len(next) > 0 {
		s.drawNextCalls(p, next)
	}
}

func (s *Stage) readerChoice(p *winui.Canvas, x, y, w, h int, title string, selected bool, activate func()) {
	bg, fg := uint32(stagePanel), uint32(stageMuted)
	if p.Hot(x, y, w, h) {
		bg = 0x34362F
	}
	if selected {
		fg = stageIvory
	}
	p.Fill(x, y, w, h, bg)
	p.Text(x+11, y+(h-23)/2, w-15, 24, 16, stageFont, 600, fg, title)
	if selected {
		p.Fill(x, y+h-3, w, 3, stageRed)
	}
	s.hit(x, y, w, h, activate)
}

func (s *Stage) drawNextCalls(p *winui.Canvas, groups []roadbook.Group) {
	dim := s.readerSettings.Next == "dim"
	ink := uint32(stageIvory)
	if dim {
		ink = stageDimInk
	}
	p.Text(39, 356+s.dy*2/3, 670, 24, 15, stageDisplay, 600, ink, "ДАЛЬШЕ ПО СТЕНОГРАММЕ")
	for i, g := range groups {
		x := 39 + (520+s.dx/2)*i
		p.Fill(x, 384+s.dy*2/3, 503+s.dx/2, 1, stageLine)
		p.Text(x, 389+s.dy*2/3, 135, 22, 17, stageMono, 550, ink, fmt.Sprintf("%.0f м", g.Distance))
		var truncated bool
		if s.readerSettings.viewMode() == "hybrid" {
			truncated = s.drawStageHybrid(p, g, image.Rect(x, 412+s.dy*2/3, x+503+s.dx/2, 489+s.dy), true, dim)
		} else {
			lines, size, clipped := stageCallLines(g.Commands, 490+s.dx/2, 77+s.dy-s.dy*2/3, 22, 17)
			truncated = clipped
			for j, line := range lines {
				p.Text(x, 412+s.dy*2/3+j*(size+4), 503+s.dx/2, size+4, size, stageFont, 550, ink, line)
			}
		}
		if truncated || len(s.sourceGroup(g).Commands) > len(g.Commands) {
			p.Text(x+360+s.dx/2, 389+s.dy*2/3, 142, 21, 15, stageFont, 500, ink, "Полный текст →")
		}
		p.Hot(x, 384+s.dy*2/3, 503+s.dx/2, 106+s.dy-s.dy*2/3)
		s.hit(x, 384+s.dy*2/3, 503+s.dx/2, 106+s.dy-s.dy*2/3, func() { s.showSource(g) })
	}
}

func (s *Stage) readerControls(p *winui.Canvas, st deskclient.State, idx int) {
	sample := st.Attempt.Sample
	s.button(p, 38, 496+s.dy, 103, 39, "← Назад", false, idx > 0, func() { s.step(-1) })
	s.button(p, 149, 496+s.dy, 126, 39, "Вперёд →", false, idx >= 0 && idx < len(st.Groups)-1, func() { s.step(1) })
	scrolled := s.readerSettings.viewMode() == "icons" && idx >= 0 && idx < len(s.ribbon.path.groups) && s.ribbon.selected != s.ribbon.path.groups[idx].focus
	s.button(p, 283, 496+s.dy, 133, 39, "К машине", false, s.cursor.manual >= 0 || scrolled, s.followCar)
	s.button(p, 751+s.dx, 496+s.dy, 99, 39, "− Позже", false, s.cursor.lead > -10, func() { s.setLead(s.cursor.lead - 0.5) })
	p.Text(860+s.dx, 505+s.dy, 82, 25, 18, stageMono, 500, stageIvory, strings.ReplaceAll(fmt.Sprintf("%+.1f с", s.cursor.lead), ".", ","))
	s.button(p, 949+s.dx, 496+s.dy, 113, 39, "+ Раньше", false, s.cursor.lead < 10, func() { s.setLead(s.cursor.lead + 0.5) })
	p.Fill(38, 555+s.dy, 1024+s.dx, 1, stageLine)
	metrics := []struct {
		x            int
		title, value string
	}{{38, "СКОРОСТЬ", fmt.Sprintf("%.0f км/ч", sample.Speed*3.6)}, {278 + s.dx/4, "ДИСТАНЦИЯ", fmt.Sprintf("%.0f м", sample.Distance)}, {516 + s.dx/2, "ВРЕМЯ СУ", stageClock(sample.Time)}}
	for _, m := range metrics {
		p.Text(m.x, 578+s.dy, 229, 24, 15, stageDisplay, 600, stageMuted, m.title)
		p.Text(m.x, 608+s.dy, 255, 52, 36, stageMono, 600, stageIvory, m.value)
	}
	if st.Attempt.Status == "running" && s.c.Seat == st.Pilot {
		s.button(p, 865+s.dx, 598+s.dy, 197, 47, "Финиш попытки", true, s.online && !s.busy, s.finish)
	} else {
		s.button(p, 865+s.dx, 598+s.dy, 197, 47, "В комнату", false, true, func() { s.view = "room" })
	}
}

func (s *Stage) setLead(value float64) {
	s.cursor.lead = clampLead(value)
	s.readerSettings.Lead = s.cursor.lead
	s.saveReaderSettings()
}

// Wrap at word boundaries, splitting exceptionally long source tokens as needed.
func stageWrap(value string, limit int) []string {
	var lines []string
	var line []rune
	for _, word := range strings.Fields(value) {
		runes := []rune(word)
		if len(line) > 0 && len(line)+1+len(runes) > limit {
			lines = append(lines, string(line))
			line = nil
		}
		if len(line) > 0 {
			line = append(line, ' ')
		}
		for len(runes) > limit {
			lines = append(lines, string(runes[:limit]))
			runes = runes[limit:]
		}
		line = append(line, runes...)
	}
	if len(line) > 0 {
		lines = append(lines, string(line))
	}
	return lines
}

func stageCallLines(commands []string, width, height, largest, smallest int) ([]string, int, bool) {
	for size := largest; ; size = max(smallest, size-2) {
		rows := max(1, height/(size+4))
		perLine := max(1, int(float64(width)/(float64(size)*0.63)))
		var lines []string
		for _, phrase := range commands {
			lines = append(lines, stageWrap(phrase, perLine)...)
			if len(lines) > rows {
				break
			}
		}
		if len(lines) <= rows {
			return lines, size, false
		}
		if size == smallest {
			lines = lines[:rows]
			lines[rows-1] += " …"
			return lines, size, true
		}
	}
}

func (s *Stage) showFull(group roadbook.Group) {
	s.fullCommands = group.Commands
	s.fullPage = 0
	s.wrapFull()
	s.fullAt = fmt.Sprintf("Отметка %.0f м", group.Distance)
}

func (s *Stage) wrapFull() {
	s.full = nil
	for _, phrase := range s.fullCommands {
		s.full = append(s.full, stageWrap(phrase, 37+s.dx/17)...)
	}
	s.fullPage = min(s.fullPage, max(0, len(s.full)-1)/s.fullRows())
}

func (s *Stage) drawFull(p *winui.Canvas) {
	p.Text(38, 91, 760, 50, 32, stageDisplay, 650, stageIvory, s.fullAt)
	s.button(p, 850+s.dx, 91, 212, 40, "К стенограмме", false, true, func() { s.full = nil })
	for i := s.fullPage * s.fullRows(); i < min(len(s.full), (s.fullPage+1)*s.fullRows()); i++ {
		p.Text(38, 166+i%s.fullRows()*42, 1024+s.dx, 40, 26, stageFont, 500, stageIvory, s.full[i])
	}
	pages := (len(s.full) + s.fullRows() - 1) / s.fullRows()
	p.Text(38, 631+s.dy, 260, 32, 20, stageMono, 500, stageMuted, fmt.Sprintf("%d / %d", s.fullPage+1, pages))
	s.button(p, 785+s.dx, 622+s.dy, 130, 44, "← Назад", false, s.fullPage > 0, func() { s.fullPage-- })
	s.button(p, 927+s.dx, 622+s.dy, 135, 44, "Вперёд →", false, s.fullPage+1 < pages, func() { s.fullPage++ })
}
