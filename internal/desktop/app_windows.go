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
	ctx        context.Context
	win        *winui.Window
	artwork    *image.RGBA
	posterView *image.RGBA
	start      StartFunc
	ips        []string
	setup      Setup
	page       string
	stage      *Stage
	roomCtx    context.Context
	endRoom    context.CancelFunc
	pending    chan launchResult
	notice     string
	focus      int
	keyboard   bool
	buttons    []menuButton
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
	w, h := p.Size()
	p.Fill(0, 0, w, h, paper)
	racingMark(p, 44, 27, red)
	p.Text(101, 20, 180, 37, 29, headline, 500, ink, "RALLYCREW")
	p.Line(293, 25, 293, 49, 1, rule)
	p.Text(312, 26, 330, 31, 17, uiFace, 600, muted, page)
	p.Text(w-179, 26, 140, 28, 17, "Bahnschrift", 600, ink, "DiRT Rally 2.0")
	p.Fill(35, 71, w-70, 2, ink)
}

type menuLayout struct {
	stacked                                                     bool
	homeArt, formArt, formCaption, udpButton, formAction        image.Rectangle
	homeActions                                                 [3]image.Rectangle
	introOffset, formTitleY, fieldX, fieldY, fieldStep, noticeY int
}

func layoutMenu(w, h int) menuLayout {
	const margin, gap = 35, 11
	right := w - margin
	l := menuLayout{stacked: h >= 1000 && h >= w*9/10, fieldStep: 93, noticeY: h - 170}
	for i := range l.homeActions {
		y := h - 116
		space := w - 2*margin - 2*gap
		x := margin + i*space/3 + i*gap
		end := margin + (i+1)*space/3 + i*gap
		if l.stacked && h >= 1250 {
			x, end, y = margin, right, y-(2-i)*(92+gap)
		}
		l.homeActions[i] = image.Rect(x, y, end, y+92)
	}
	formSplit := 470 + (w-1100)*45/100
	l.formAction = image.Rect(formSplit+31, h-93, right, h-33)
	if l.stacked {
		artBottom := l.homeActions[0].Min.Y - 22
		artH := min((right-margin)*3/4, artBottom-248)
		l.introOffset = (artBottom - 248 - artH) / 2
		l.homeArt = image.Rect(margin, 248+l.introOffset, right, 248+l.introOffset+artH)
		// In a tall window the poster and its caption form a banner above the fields.
		bannerH := min((right-margin)*3/8, h-740)
		photoEnd := margin + bannerH*4/3
		l.formArt = image.Rect(margin, 94, photoEnd, 94+bannerH)
		l.formCaption = image.Rect(photoEnd+gap, 94, right, l.formArt.Max.Y-56)
		l.udpButton = image.Rect(l.formCaption.Min.X, l.formCaption.Max.Y+9, right, l.formArt.Max.Y)
		l.fieldX, l.formTitleY = margin, l.formArt.Max.Y+22
	} else {
		left := 411 + (w-1100)/3
		l.homeArt = image.Rect(left, 91, right, l.homeActions[0].Min.Y-22)
		l.introOffset = (h - 720) / 2
		l.formArt = image.Rect(margin, 94, formSplit, h-300)
		l.formCaption = image.Rect(margin, l.formArt.Max.Y, formSplit, h-154)
		l.udpButton = image.Rect(margin, h-145, formSplit, h-98)
		l.fieldX, l.formTitleY = l.formAction.Min.X, 97
	}
	l.fieldY = l.formTitleY + 77
	spare := max(0, l.noticeY-l.fieldY-376)
	stepExtra := min(42, spare/6)
	l.fieldStep += stepExtra
	titleOffset := (spare - 3*stepExtra) / 2
	l.formTitleY += titleOffset
	l.fieldY += titleOffset
	return l
}

func posterCrop(source image.Rectangle, w, h int) image.Rectangle {
	sw, sh := source.Dx(), source.Dy()
	cw, ch := sw, sh
	if sw*h > sh*w {
		cw = max(1, sh*w/h)
	} else {
		ch = max(1, sw*h/w)
	}
	x, y := source.Min.X+(sw-cw)/2, source.Min.Y+(sh-ch)/2
	return image.Rect(x, y, x+cw, y+ch)
}

func (m *menu) drawPoster(p *winui.Canvas, r image.Rectangle) {
	crop := posterCrop(m.artwork.Bounds(), r.Dx(), r.Dy())
	if m.posterView == nil || m.posterView.Bounds() != crop {
		m.posterView = m.artwork.SubImage(crop).(*image.RGBA)
	}
	p.Image(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), m.posterView)
}

func (m *menu) home(p *winui.Canvas) {
	header(p, "Сервис-парк")
	w, h := p.Size()
	l := layoutMenu(w, h)
	m.drawPoster(p, l.homeArt)
	dy := l.introOffset
	if l.stacked {
		p.Fill(35, 91+dy, w-70, 7, red)
		p.Text(34, 106+dy, 265, 131, 109, headline, 500, ink, "RALLY")
		p.Text(293, 106+dy, 270, 131, 109, headline, 500, red, "CREW")
		x := w * 58 / 100
		p.Text(x, 110+dy, w-35-x, 87, 31, uiFace, 700, ink, "Комната пилота\nи штурмана")
		p.Text(x, 207+dy, w-35-x, 31, 17, uiFace, 500, muted, "Совместный заезд в DiRT Rally 2.0")
	} else {
		p.Fill(35, 91, l.homeArt.Min.X-49, 7, red)
		p.Text(34, 130+dy, 375, 130, 109, headline, 500, ink, "RALLY")
		p.Text(34, 239+dy, 375, 134, 115, headline, 500, red, "CREW")
		p.Fill(38, 403+dy, 54, 5, ink)
		p.Text(35, 430+dy, 358, 88, 31, uiFace, 700, ink, "Комната пилота\nи штурмана")
		p.Text(36, l.homeArt.Max.Y-34, 355, 32, 17, uiFace, 500, muted, "Совместный заезд в DiRT Rally 2.0")
	}
	labels := []string{"Демозаезд", "Создать комнату", "Войти по ссылке"}
	captions := []string{"Учебный спецучасток", "Ваш экипаж и телеметрия DR2", "Подключение к напарнику"}
	modes := []string{"demo", "host", "join"}
	for i, title := range labels {
		r := l.homeActions[i]
		x, y := r.Min.X, r.Min.Y
		bg := uint32(ink)
		fg := uint32(paper)
		secondary := uint32(0xD5D4C9)
		if i == 0 {
			bg = red
			secondary = 0xFFEBDE
		}
		active := m.button(p, x, y, r.Dx(), r.Dy(), func() { m.setup.Mode = modes[i]; m.show("form") })
		if active {
			if i == 0 {
				bg = 0xAD251B
			} else {
				bg = 0x393E37
			}
		}
		p.Fill(x, y, r.Dx(), r.Dy(), bg)
		p.Text(x+18, y+10, r.Dx()-56, 42, 26, uiFace, 700, fg, title)
		p.Text(x+19, y+55, r.Dx()-36, 30, 16, uiFace, 400, secondary, captions[i])
		tip := r.Max.X - 21
		p.Line(tip-18, y+30, tip, y+30, 2, fg)
		p.Line(tip-6, y+24, tip, y+30, 2, fg)
		p.Line(tip-6, y+36, tip, y+30, 2, fg)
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
	w, h := p.Size()
	l := layoutMenu(w, h)
	m.drawPoster(p, l.formArt)
	info := l.formCaption
	if mode == "demo" && l.stacked {
		info.Max.Y = l.formArt.Max.Y
	}
	p.Fill(info.Min.X, info.Min.Y, info.Dx(), info.Dy(), ink)
	textY := info.Min.Y + (info.Dy()-146)/2
	p.Text(info.Min.X+20, textY+16, info.Dx()-45, 60, 46, headline, 500, paper, "RALLYCREW")
	caption := map[string]string{"demo": "Минутный учебный заезд с готовой стенограммой.", "host": "Выберите адрес Radmin VPN, чтобы пригласить напарника.", "join": "Откройте место экипажа по приглашению хоста."}[mode]
	p.Text(info.Min.X+21, textY+81, info.Dx()-51, 63, 19, uiFace, 400, paper, caption)
	x, fieldW := l.fieldX, w-35-l.fieldX
	p.Text(x-1, l.formTitleY, fieldW+4, 67, 44, uiFace, 700, ink, title)
	y := l.fieldY
	field := func(label, value string, run func()) {
		p.Text(x+2, y, fieldW-16, 24, 16, uiFace, 600, muted, label)
		bg := uint32(0xE8E2D6)
		if m.button(p, x, y+27, fieldW, 49, run) {
			bg = 0xDCD6C9
		}
		p.Fill(x, y+27, fieldW, 49, bg)
		p.Text(x+13, y+35, fieldW-62, 31, 21, uiFace, 500, ink, value)
		p.Text(x+fieldW-33, y+36, 23, 29, 21, uiFace, 600, muted, "›")
		y += l.fieldStep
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
		p.Text(x+2, y+12, fieldW-16, 62, 18, uiFace, 600, muted, "Личное приглашение · имя из комнаты сохранится")
		y += l.fieldStep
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
		r := l.udpButton
		if m.button(p, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), func() {
			message, err := gameconfig.Configure(m.setup.UDP)
			if err != nil {
				message = err.Error()
			}
			m.win.Message("Телеметрия DiRT Rally 2.0", message)
		}) {
			color = red
		}
		p.Fill(r.Min.X, r.Min.Y, r.Dx(), r.Dy(), color)
		p.Text(r.Min.X+18, r.Min.Y+7, r.Dx()-32, 35, 21, uiFace, 600, paper, "Настроить UDP в игре")
	}
	if m.notice != "" {
		p.Text(x, l.noticeY, fieldW, 72, 17, uiFace, 600, red, m.notice)
	}
	primary := l.formAction
	back := m.button(p, 35, primary.Min.Y, 213, 60, func() { m.show("home") })
	backColor := uint32(muted)
	if back {
		backColor = red
	}
	p.Text(39, primary.Min.Y+14, 205, 36, 23, uiFace, 600, backColor, "←  В сервис-парк")
	action := "Открыть комнату"
	if mode == "join" {
		action = "Подключиться"
	}
	if mode == "demo" {
		action = "Начать демозаезд"
	}
	color := uint32(red)
	if m.button(p, primary.Min.X, primary.Min.Y, primary.Dx(), primary.Dy(), m.connect) {
		color = 0xB52619
	}
	if m.pending != nil {
		action = "Подключение…"
		color = muted
	}
	p.Fill(primary.Min.X, primary.Min.Y, primary.Dx(), primary.Dy(), color)
	p.Text(primary.Min.X+19, primary.Min.Y+10, primary.Dx()-35, 44, 27, uiFace, 700, paper, action)
}
