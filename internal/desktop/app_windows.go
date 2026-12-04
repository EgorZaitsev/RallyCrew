// Package desktop provides the Windows service park and in-room crew displays.
package desktop

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"net/url"
	"strconv"
	"strings"

	"rallycrew/internal/deskclient"
	"rallycrew/internal/gameconfig"
	"rallycrew/internal/winui"
)

//go:embed art/gravel.png
var poster []byte

type Setup struct{ Mode, Name, Invite, IP, Port, UDP string }
type StartFunc func(context.Context, Setup) (string, error)

type launchResult struct {
	client *deskclient.Client
	err    error
}
type menu struct {
	ctx      context.Context
	win      *winui.Window
	artwork  *image.RGBA
	start    StartFunc
	ips      []string
	setup    Setup
	page     string
	stage    *Stage
	roomCtx  context.Context
	endRoom  context.CancelFunc
	pending  chan launchResult
	notice   string
	focus    int
	keyboard bool
	buttons  []menuButton
}
type menuButton struct {
	x, y, w, h int
	run        func()
}

func Run(parent context.Context, ips []string, initial Setup, start StartFunc) error {
	pic, err := png.Decode(bytes.NewReader(poster))
	if err != nil {
		return fmt.Errorf("иллюстрация меню: %w", err)
	}
	img := image.NewRGBA(pic.Bounds())
	draw.Draw(img, img.Bounds(), pic, pic.Bounds().Min, draw.Src)
	ctx, cancel := context.WithCancel(parent)

	m := &menu{ctx: ctx, artwork: img, start: start, ips: ips, setup: initial, page: "home"}
	defer func() {
		cancel()
		if m.pending != nil {
			<-m.pending
		}
	}()
	if m.setup.IP == "" {
		m.setup.IP = "127.0.0.1"
	}
	if m.setup.Port == "" {
		m.setup.Port = "8787"
	}
	if m.setup.UDP == "" {
		m.setup.UDP = "20777"
	}
	return winui.Run(ctx, "RallyCrew", m.paint, m.click, m.key, func(w *winui.Window) {
		m.win = w
		if initial.Mode != "" {
			m.connect()
		}
	})
}

func (m *menu) connect() {
	if m.pending != nil {
		return
	}
	choice := m.setup
	u, err := url.Parse(choice.Invite)
	if choice.Mode == "join" && err == nil && u.Query().Get("key") != "" {
		choice.Name = ""
	}
	m.roomCtx, m.endRoom = context.WithCancel(m.ctx)
	m.pending = make(chan launchResult, 1)
	m.notice = ""
	go func(ctx context.Context, out chan<- launchResult) {
		link, err := m.start(ctx, choice)
		var c *deskclient.Client
		if err == nil {
			c, err = deskclient.New(ctx, link)
		}
		out <- launchResult{c, err}
	}(m.roomCtx, m.pending)
}
func (m *menu) leave() {
	if m.stage != nil {
		m.stage.closeOverlay()
	}
	if m.endRoom != nil {
		m.endRoom()
		m.endRoom = nil
	}
	m.stage = nil
	m.pending = nil
	m.notice = ""
	m.show("home")
}
func (m *menu) show(page string) {
	m.page = page
	m.focus = 0
	m.buttons = nil
	m.notice = ""
}
func (m *menu) paint(p *winui.Canvas) {
	if m.pending != nil {
		select {
		case out := <-m.pending:
			m.pending = nil
			if out.err != nil {
				m.endRoom()
				m.endRoom = nil
				m.show("form")
				m.notice = out.err.Error()
			} else {
				m.stage = NewStage(m.roomCtx, m.win, out.client, m.leave)
			}
		default:
		}
	}
	if m.stage != nil {
		m.stage.Draw(p)
		return
	}
	m.buttons = m.buttons[:0]
	if m.page == "home" {
		m.home(p)
	} else {
		m.form(p)
	}
}
func (m *menu) click(x, y int) {
	m.keyboard = false
	if m.pending != nil {
		return
	}
	if m.stage != nil {
		m.stage.Click(x, y)
		return
	}
	for i, b := range m.buttons {
		if x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
			m.focus = i
			b.run()
			return
		}
	}
}
func (m *menu) key(v int) {
	if m.pending != nil {
		return
	}
	if m.stage != nil {
		m.stage.Key(v)
		return
	}
	n := len(m.buttons)
	if n == 0 {
		return
	}
	switch v {
	case 9, 39, 40:
		m.keyboard = true
		m.focus = (m.focus + 1) % n
	case 37, 38:
		m.keyboard = true
		m.focus = (m.focus + n - 1) % n
	case 13, 32:
		if m.focus < n {
			m.buttons[m.focus].run()
		}
	case 27:
		m.show("home")
	}
}

const (
	paper    = 0xF5EFDF
	ink      = 0x191B18
	red      = 0xDC3624
	muted    = 0x55574D
	rule     = 0xB9B3A7
	headline = "Impact"
	uiFace   = "Segoe UI"
)

func (m *menu) button(p *winui.Canvas, x, y, w, h int, run func()) bool {
	i := len(m.buttons)
	m.buttons = append(m.buttons, menuButton{x, y, w, h, run})
	return m.pending == nil && (p.Hot(x, y, w, h) || (m.keyboard && i == m.focus))
}
func racingMark(p *winui.Canvas, x, y int, color uint32) {
	for _, dx := range []int{0, 14, 28} {
		p.Line(x+dx, y+19, x+dx+11, y, 8, color)
	}
}
func header(p *winui.Canvas, page string) {
	p.Fill(0, 0, 1100, 720, paper)
	racingMark(p, 44, 27, red)
	p.Text(101, 20, 180, 37, 29, headline, 500, ink, "RALLYCREW")
	p.Line(293, 25, 293, 49, 1, rule)
	p.Text(312, 26, 330, 31, 17, uiFace, 600, muted, page)
	p.Text(921, 26, 140, 28, 17, "Bahnschrift", 600, ink, "DiRT Rally 2.0")
	p.Fill(35, 71, 1030, 2, ink)
}
func (m *menu) home(p *winui.Canvas) {
	header(p, "Сервис-парк")
	p.Image(411, 91, 654, 491, m.artwork)
	p.Fill(35, 91, 362, 7, red)
	p.Text(34, 130, 375, 130, 109, headline, 500, ink, "RALLY")
	p.Text(34, 239, 375, 134, 115, headline, 500, red, "CREW")
	p.Fill(38, 403, 54, 5, ink)
	p.Text(35, 430, 358, 88, 31, uiFace, 700, ink, "Комната пилота\nи штурмана")
	p.Text(36, 548, 355, 32, 17, uiFace, 500, muted, "Совместный заезд в DiRT Rally 2.0")
	labels := []string{"Демозаезд", "Создать комнату", "Войти по ссылке"}
	captions := []string{"Учебный спецучасток", "Ваш экипаж и телеметрия DR2", "Подключение к напарнику"}
	modes := []string{"demo", "host", "join"}
	for i, title := range labels {
		x := 35 + i*347
		bg := uint32(ink)
		fg := uint32(paper)
		secondary := uint32(0xD5D4C9)
		if i == 0 {
			bg = red
			secondary = 0xFFEBDE
		}
		active := m.button(p, x, 604, 336, 92, func() { m.setup.Mode = modes[i]; m.show("form") })
		if active {
			if i == 0 {
				bg = 0xAD251B
			} else {
				bg = 0x393E37
			}
		}
		p.Fill(x, 604, 336, 92, bg)
		p.Text(x+18, 614, 280, 42, 26, uiFace, 700, fg, title)
		p.Text(x+19, 659, 300, 30, 16, uiFace, 400, secondary, captions[i])
		p.Line(x+297, 634, x+315, 634, 2, fg)
		p.Line(x+309, 628, x+315, 634, 2, fg)
		p.Line(x+309, 640, x+315, 634, 2, fg)
	}
}
func (m *menu) edit(title, hint string, value *string, port bool) {
	v, ok := m.win.Input(title, hint, *value)
	if !ok {
		return
	}
	v = strings.TrimSpace(v)
	if port {
		n, err := strconv.ParseUint(v, 10, 16)
		if err != nil || n == 0 {
			m.notice = "Укажите номер порта от 1 до 65535."
			return
		}
	}
	*value = v
	m.notice = ""
}
func (m *menu) cycleIP() {
	for i, v := range m.ips {
		if m.setup.IP == v {
			m.setup.IP = m.ips[(i+1)%len(m.ips)]
			return
		}
	}
	if len(m.ips) > 0 {
		m.setup.IP = m.ips[0]
	}
}
func (m *menu) form(p *winui.Canvas) {
	mode := m.setup.Mode
	title := map[string]string{"demo": "Демозаезд", "host": "Создать комнату", "join": "Войти по ссылке"}[mode]
	header(p, title)
	p.Image(35, 94, 435, 326, m.artwork)
	p.Fill(35, 420, 435, 146, ink)
	p.Text(55, 436, 390, 60, 46, headline, 500, paper, "RALLYCREW")
	caption := map[string]string{"demo": "Минутный учебный заезд с готовой стенограммой.", "host": "Выберите адрес Radmin VPN, чтобы пригласить напарника.", "join": "Откройте место экипажа по приглашению хоста."}[mode]
	p.Text(56, 501, 384, 63, 19, uiFace, 400, paper, caption)
	p.Text(500, 97, 568, 67, 44, uiFace, 700, ink, title)
	y := 174
	field := func(label, value string, run func()) {
		p.Text(503, y, 548, 24, 16, uiFace, 600, muted, label)
		bg := uint32(0xE8E2D6)
		if m.button(p, 501, y+27, 564, 49, run) {
			bg = 0xDCD6C9
		}
		p.Fill(501, y+27, 564, 49, bg)
		p.Text(514, y+35, 502, 31, 21, uiFace, 500, ink, value)
		p.Text(1032, y+36, 23, 29, 21, uiFace, 600, muted, "›")
		y += 93
	}
	if mode == "join" {
		label := "Вставить приглашение"
		u, err := url.Parse(m.setup.Invite)
		if err == nil && u.Host != "" {
			label = u.Host
		}
		field("Ссылка комнаты или личная ссылка штурмана", label, func() {
			m.edit("Вход в экипаж", "Вставьте ссылку, скопированную в RallyCrew.", &m.setup.Invite, false)
		})
	}
	username := m.setup.Name
	if username == "" {
		username = "По умолчанию"
	}
	personalLink, _ := url.Parse(m.setup.Invite)
	if mode == "join" && personalLink != nil && personalLink.Query().Get("key") != "" {
		p.Text(503, y+12, 548, 62, 18, uiFace, 600, muted, "Личное приглашение · имя из комнаты сохранится")
		y += 93
	} else {
		field("Имя участника", username, func() {
			m.edit("Имя участника", "Как подписать вас в экипаже?", &m.setup.Name, false)
		})
	}
	if mode != "join" {
		field("Сетевой интерфейс · нажмите для выбора", m.setup.IP, m.cycleIP)
		field("TCP-порт комнаты", m.setup.Port, func() {
			m.edit("Порт комнаты", "Входящий TCP-порт на компьютере хоста.", &m.setup.Port, true)
		})
	}
	if mode != "demo" {
		field("Локальный UDP-порт игры", m.setup.UDP, func() {
			m.edit("Порт телеметрии", "Порт приёма UDP на этом компьютере.", &m.setup.UDP, true)
		})
		color := uint32(ink)
		if m.button(p, 35, 575, 435, 47, func() {
			message, err := gameconfig.Configure(m.setup.UDP)
			if err != nil {
				message = err.Error()
			}
			m.win.Message("Телеметрия DiRT Rally 2.0", message)
		}) {
			color = red
		}
		p.Fill(35, 575, 435, 47, color)
		p.Text(53, 582, 403, 35, 21, uiFace, 600, paper, "Настроить UDP в игре")
	}
	if m.notice != "" {
		p.Text(501, 550, 564, 72, 17, uiFace, 600, red, m.notice)
	}
	back := m.button(p, 35, 627, 213, 60, func() { m.show("home") })
	backColor := uint32(muted)
	if back {
		backColor = red
	}
	p.Text(39, 641, 205, 36, 23, uiFace, 600, backColor, "←  В сервис-парк")
	action := "Открыть комнату"
	if mode == "join" {
		action = "Подключиться"
	}
	if mode == "demo" {
		action = "Начать демозаезд"
	}
	color := uint32(red)
	if m.button(p, 501, 627, 564, 60, m.connect) {
		color = 0xB52619
	}
	if m.pending != nil {
		action = "Подключение…"
		color = muted
	}
	p.Fill(501, 627, 564, 60, color)
	p.Text(520, 637, 529, 44, 27, uiFace, 700, paper, action)
}
