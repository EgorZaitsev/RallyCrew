package desktop

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"sort"
	"strings"
	"time"

	"rallycrew/internal/deskclient"
	"rallycrew/internal/roadbook"
	"rallycrew/internal/winui"
)

type stageRibbonDetail struct {
	roadbook.Symbol
	distance string
}
type stageRibbonItem struct {
	stageRibbonDetail
	details  []stageRibbonDetail
	x, width float64 // in main-sign widths
	group    int
}

type stageRibbonGroup struct {
	start, focus, end int
	phraseStarts      []int
}
type stageRibbonPath struct {
	symbols []stageRibbonItem
	groups  []stageRibbonGroup
}

// Coordinates use one unscaled primary pictogram as their unit. Its centre
// stays on the tracking marker even when it has a long train of qualifiers.
func (item stageRibbonItem) stripStep() float64 {
	return min(0.43, 3.46/float64(max(1, len(item.details))))
}

func (item stageRibbonItem) stripRight() float64 {
	return 0.65 + float64(len(item.details))*item.stripStep()
}

func (p stageRibbonPath) place(layout string) {
	x := 0.0
	for _, g := range p.groups {
		for i := g.start; i < g.end; i++ {
			item := &p.symbols[i]
			if layout == "strip" {
				item.x = x + 0.60
				x = item.x + item.stripRight() + 0.35
			} else {
				item.x = x + item.width/2
				x += item.width + 0.21
			}
		}
		x += 0.68
	}
}

func stageDigits(s string) string {
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return ""
		}
	}
	return s
}

func stageOldSymbols(g roadbook.Group, i int) []roadbook.Symbol {
	phrase := g.Commands[i]
	n, rest, found := strings.Cut(phrase, " м")
	var out []roadbook.Symbol
	if found && stageDigits(n) != "" && (rest == "" || strings.HasPrefix(rest, " — ")) {
		out = append(out, roadbook.Symbol{ID: "distance", Value: n})
		if rest == "" {
			return out
		}
	}
	id := ""
	if len(g.Signs) == 0 {
		id = roadbook.SignFor(phrase)
	} else if i < len(g.Signs) {
		id = g.Signs[i]
	}
	out = append(out, roadbook.Symbol{ID: id})
	if i < len(g.Extras) {
		for _, extra := range g.Extras[i] {
			out = append(out, roadbook.Symbol{ID: extra, Role: "modifier"})
		}
	}
	return out
}

func stageRibbonPhrase(raw []roadbook.Symbol) []stageRibbonDetail {
	var out []stageRibbonDetail
	var meters []string
	primary := -1
	for _, sym := range raw {
		sym.Value = stageDigits(sym.Value)
		if sym.ID == "distance" && sym.Value != "" {
			meters = append(meters, sym.Value)
			continue
		}
		if !stageKnownSigns()[sym.ID] {
			sym.ID = "unknown"
			sym.Value = ""
		}
		if sym.Role != "modifier" && primary < 0 {
			primary = len(out)
		}
		out = append(out, stageRibbonDetail{Symbol: sym})
	}
	badge := strings.Join(meters, " / ")
	if len(out) == 0 {
		id := "unknown"
		if badge != "" {
			id = "distance"
		}
		return []stageRibbonDetail{{Symbol: roadbook.Symbol{ID: id}, distance: badge}}
	}
	// Prefix warnings belong to the same manoeuvre. Put them immediately
	// after it while retaining order among the other symbols.
	if primary > 0 {
		main := out[primary]
		copy(out[1:primary+1], out[:primary])
		out[0] = main
	}
	out[0].distance = badge
	return out
}

// Files from old hosts may not have unit boundaries. Preserve their phrases
// as individual cards; current books carry canonical cue units from ZTMZ.
func stageUnitStarts(g roadbook.Group) []int {
	if len(g.CueUnits) > 0 && g.CueUnits[0] == 0 {
		valid := true
		for i, n := range g.CueUnits {
			if n < 0 || n >= len(g.Commands) || i > 0 && n <= g.CueUnits[i-1] {
				valid = false
				break
			}
		}
		if valid {
			return g.CueUnits
		}
	}
	starts := make([]int, len(g.Commands))
	for i := range starts {
		starts[i] = i
	}
	return starts
}

func stageUnit(g roadbook.Group, first, end int) stageRibbonItem {
	var parts []stageRibbonDetail
	for i := first; i < end; i++ {
		parts = append(parts, stagePhraseItems(g, i)...)
	}
	main := 0
	for j, part := range parts {
		if part.Role != "modifier" && part.ID != "distance" {
			main = j
			break
		}
	}
	item := stageRibbonItem{stageRibbonDetail: parts[main], width: 1.12}
	item.details = append(item.details, parts[:main]...)
	item.details = append(item.details, parts[main+1:]...)
	return item
}

func buildStageRibbon(groups []roadbook.Group) stageRibbonPath {
	var path stageRibbonPath
	for gi, g := range groups {
		record := stageRibbonGroup{start: len(path.symbols), focus: -1}
		starts := stageUnitStarts(g)
		for unit, first := range starts {
			end := len(g.Commands)
			if unit+1 < len(starts) {
				end = starts[unit+1]
			}
			for i := first; i < end; i++ {
				record.phraseStarts = append(record.phraseStarts, len(path.symbols))
			}
			sym := stageUnit(g, first, end)
			sym.group = gi
			if record.focus < 0 && sym.Role != "modifier" && sym.ID != "distance" {
				record.focus = len(path.symbols)
			}
			path.symbols = append(path.symbols, sym)
		}
		record.end = len(path.symbols)
		if record.focus < 0 {
			record.focus = record.start
		}
		path.groups = append(path.groups, record)
	}
	path.place("card")
	return path
}

func stagePhraseItems(g roadbook.Group, i int) []stageRibbonDetail {
	if len(g.Symbols) == 0 {
		return stageRibbonPhrase(stageOldSymbols(g, i))
	}
	if i < len(g.Symbols) {
		return stageRibbonPhrase(g.Symbols[i])
	}
	return stageRibbonPhrase(nil)
}

func (p stageRibbonPath) budgetRange(book []roadbook.Group, idx int, mode string, limit int) (int, int) {
	if limit == 0 {
		return p.rangeFor(idx, mode)
	}
	current := p.groups[idx]
	if mode == "hide" {
		return current.start, current.end
	}
	preview := roadbook.Preview(book, idx, limit)
	if len(preview) <= 1 {
		return current.start, current.end
	}
	last := p.groups[idx+len(preview)-1]
	n := len(preview[len(preview)-1].Commands)
	if n < len(last.phraseStarts) {
		return current.start, last.phraseStarts[n]
	}
	return current.start, last.end
}

func (p stageRibbonPath) rangeFor(idx int, next string) (int, int) {
	if next == "hide" {
		return p.groups[idx].start, p.groups[idx].end
	}
	first := p.groups[max(0, idx-1)].start
	last := idx
	if next != "hide" {
		last = min(idx+2, len(p.groups)-1)
	}
	return first, p.groups[last].end
}

const ribbonDuration = 390 * time.Millisecond

type stageRibbonMotion struct {
	from, target float64
	start        time.Time
}

func (m stageRibbonMotion) position(now time.Time) (float64, bool) {
	if m.start.IsZero() {
		return m.target, false
	}
	t := float64(now.Sub(m.start)) / float64(ribbonDuration)
	if t >= 1 {
		return m.target, false
	}
	t = max(0, t)
	ease := t * t * (3 - 2*t)
	return m.from + (m.target-m.from)*ease, true
}

func (m *stageRibbonMotion) goTo(x float64, now time.Time, animated bool) {
	if !animated {
		*m = stageRibbonMotion{from: x, target: x}
		return
	}
	if x == m.target {
		return
	}
	from, _ := m.position(now)
	// A restart or leap over several records should not fly past the
	// entire roadbook. Only the final approach to the new sign is visible.
	from = x + max(-6.0, min(6.0, from-x))
	*m = stageRibbonMotion{from: from, target: x, start: now}
}

type stageRibbonState struct {
	source                    []roadbook.Group
	path                      stageRibbonPath
	route, direction, attempt string
	index, selected           int
	lo, hi                    int
	motion                    stageRibbonMotion
	layout                    string
}

func (r *stageRibbonState) refresh(st deskclient.State, idx int, mode string, limit int, layout string, now time.Time) {
	rebuild := len(st.Groups) != len(r.source)
	if !rebuild && len(st.Groups) > 0 && &r.source[0] != &st.Groups[0] {
		rebuild = !reflect.DeepEqual(r.source, st.Groups)
	}
	reset := rebuild || r.attempt != st.Attempt.ID || r.route != st.Route || r.direction != st.Direction
	if rebuild {
		r.path = buildStageRibbon(st.Groups)
	}
	changedLayout := r.layout != layout
	if changedLayout || rebuild && layout == "strip" {
		r.path.place(layout)
		r.layout = layout
	}
	r.source = st.Groups
	r.attempt, r.route, r.direction = st.Attempt.ID, st.Route, st.Direction
	group := r.path.groups[idx]
	if reset || idx != r.index {
		r.selected = group.focus
	}
	r.index = idx
	r.lo, r.hi = r.path.budgetRange(st.Groups, idx, mode, limit)
	if r.selected < r.lo || r.selected >= r.hi {
		r.selected = group.focus
	}
	if group.start < group.end {
		r.motion.goTo(r.path.symbols[r.selected].x, now, !reset && !changedLayout)
	}
}

func (s *Stage) moveRibbon(step int) {
	r := &s.ribbon
	if r.index < 0 || r.index >= len(r.path.groups) {
		return
	}
	lo, hi := r.lo, r.hi
	if hi <= lo {
		return
	}
	r.selected = min(hi-1, max(lo, r.selected+step))
	r.motion.goTo(r.path.symbols[r.selected].x, time.Now(), true)
}

var stageCommandSkins = [2]*image.RGBA{
	stageRoundedSkin(200, 254, 15, color.NRGBA{42, 46, 40, 255}, color.NRGBA{91, 96, 81, 255}),
	stageRoundedSkin(200, 254, 15, color.NRGBA{40, 40, 40, 255}, color.NRGBA{66, 66, 66, 255}),
}

func stageDetailPriority(id string) int {
	switch id {
	case "no-cut", "caution", "double-caution":
		return 0
	}
	if strings.HasPrefix(id, "rocks") || strings.HasPrefix(id, "logs") {
		return 1
	}
	return 2
}

func stageVisibleDetails(details []stageRibbonDetail) ([]stageRibbonDetail, int) {
	const fit = 4
	if len(details) <= fit {
		return details, 0
	}
	// Leave a position for +N. Keep dangers in view before routine qualifiers.
	var selected [fit - 1]int
	n := 0
	for priority := 0; priority < 3 && n < len(selected); priority++ {
		for i, d := range details {
			if stageDetailPriority(d.ID) == priority {
				selected[n] = i
				n++
				if n == len(selected) {
					break
				}
			}
		}
	}
	sort.Ints(selected[:n])
	kept := make([]stageRibbonDetail, 0, n)
	for _, i := range selected[:n] {
		kept = append(kept, details[i])
	}
	return kept, len(details) - len(kept)
}

type stageSignScale float64

func (s stageSignScale) px(n int) int {
	return max(1, int(math.Round(float64(n)*float64(s))))
}

func stageRibbonSizing(b image.Rectangle, overlayPercent int) (float64, stageSignScale) {
	if overlayPercent > 0 {
		scale := stageSignScale(float64(overlayPercent) / 100)
		return 69 * float64(scale), scale
	}
	return min(131.0, min(float64(b.Dy())*0.58, float64(b.Dx())/8.9)), 1
}

func (s stageSignScale) badge(value string, meters bool, edge int) stageBadge {
	// Compute the type and padding in 100% coordinates, then scale them
	// together, including the minimum font size used for small qualifiers.
	b := stageBadgeFor(value, meters, int(math.Round(float64(edge)/float64(s))))
	b.width, b.height = s.px(b.width), s.px(b.height)
	b.digitWidth, b.digitSize = s.px(b.digitWidth), s.px(b.digitSize)
	if b.unitWidth > 0 {
		b.unitWidth, b.unitSize = s.px(b.unitWidth), s.px(b.unitSize)
	}
	return b
}

func (s *Stage) drawRibbonItem(p *winui.Canvas, item stageRibbonItem, cx, cy, edge int, dim bool, scale stageSignScale) {
	h := edge * 125 / 100
	top := cy - h/2
	skin := stageCommandSkins[0]
	if dim {
		skin = stageCommandSkins[1]
	}
	p.Image(cx-edge/2, top, edge, h, skin)
	if item.ID == "distance" && item.distance != "" && len(item.details) == 0 {
		badge := scale.badge(item.distance, true, edge)
		badge.draw(p, cx, cy-badge.height/2, item.distance, dim)
		return
	}
	mainEdge := edge * 65 / 100
	mainY := top + (h-mainEdge)/2
	if len(item.details) > 0 {
		mainY = top + edge*20/100
	}
	if item.distance != "" {
		badge := scale.badge(item.distance, true, edge*85/100)
		badge.draw(p, cx, top+scale.px(4), item.distance, dim)
		mainY = max(mainY, top+badge.height+scale.px(7))
	}
	icon := s.sprite(item.ID)
	bmp := icon.color
	if dim {
		bmp = icon.gray
	}
	if bmp != nil {
		p.Image(cx-mainEdge/2, mainY, mainEdge, mainEdge, bmp)
	}
	if item.Value != "" {
		badge := scale.badge(item.Value, item.ID == "continues", mainEdge)
		badge.draw(p, cx, mainY+mainEdge-badge.height/2, item.Value, dim)
	}
	details, extra := stageVisibleDetails(item.details)
	if len(details) == 0 {
		return
	}
	n := len(details)
	if extra > 0 {
		n++
	}
	sz := max(scale.px(16), mainEdge*36/100)
	gap := max(scale.px(2), edge/45)
	sz = max(1, min(sz, (edge-scale.px(14)-gap*(n-1))/n))
	start := cx - (n*sz+(n-1)*gap)/2
	y := top + h - sz - max(scale.px(7), edge/16)
	for i, d := range details {
		x := start + i*(sz+gap)
		img := s.sprite(d.ID).mini
		if dim {
			img = s.sprite(d.ID).miniGray
		}
		if img != nil {
			p.Image(x, y, sz, sz, img)
		}
		if d.Value != "" {
			label := d.Value
			if d.ID == "continues" {
				label += " м"
			}
			p.Text(x+sz/2, y+sz-scale.px(9), sz/2+scale.px(9), scale.px(15), scale.px(12), stageMono, 650, stageIvory, label)
		}
	}
	if extra > 0 {
		p.Text(start+(n-1)*(sz+gap), y+(sz-scale.px(19))/2, sz+scale.px(4), scale.px(21), scale.px(15), stageMono, 600, stageMuted, fmt.Sprintf("+%d", extra))
	}
}

func (s *Stage) drawStripItem(p *winui.Canvas, item stageRibbonItem, x, cy, edge int, base float64, dim bool, scale stageSignScale) {
	if item.ID == "distance" && item.distance != "" {
		badge := scale.badge(item.distance, true, edge)
		badge.draw(p, x, cy-badge.height/2, item.distance, dim)
	} else {
		s.drawStripSign(p, item.stageRibbonDetail, x, cy, edge, false, dim, scale)
	}
	step := item.stripStep() * base
	size := max(1, int(step*0.88))
	for i, detail := range item.details {
		dx := int(math.Round(0.65*base + (float64(i)+0.5)*step))
		s.drawStripSign(p, detail, x+dx, cy, size, true, dim, scale)
	}
}

func (s *Stage) drawStripSign(p *winui.Canvas, d stageRibbonDetail, x, cy, size int, small, dim bool, scale stageSignScale) {
	icon := s.sprite(d.ID)
	bmp := icon.color
	if dim {
		bmp = icon.gray
	}
	if small {
		bmp = icon.mini
		if dim {
			bmp = icon.miniGray
		}
	}
	if bmp != nil && d.ID != "distance" {
		p.Image(x-size/2, cy-size/2, size, size, bmp)
	}
	if d.distance != "" {
		badge := scale.badge(d.distance, true, size)
		top := cy - size/2 - badge.height - scale.px(4)
		if d.ID == "distance" {
			top = cy - badge.height/2
		}
		badge.draw(p, x, top, d.distance, dim)
	}
	if d.Value != "" && d.ID != "distance" {
		badge := scale.badge(d.Value, d.ID == "continues", size)
		badge.draw(p, x, cy+size/2+scale.px(2), d.Value, dim)
	}
}

// The main window keeps its scrolling track centred on the selected sign.
func (s *Stage) drawRibbon(p *winui.Canvas, st deskclient.State, idx int, b image.Rectangle, interactive bool) {
	if b.Empty() || idx < 0 || idx >= len(st.Groups) {
		return
	}
	now := time.Now()
	r := &s.ribbon
	layout := s.readerSettings.iconLayout()
	r.refresh(st, idx, s.readerSettings.Next, s.readerSettings.Limit, layout, now)
	group := r.path.groups[idx]
	if group.start >= group.end {
		return
	}
	position, moving := r.motion.position(now)
	if moving {
		p.Animate()
	}
	base, scale := stageRibbonSizing(b, 0)
	cx, cy := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2+scale.px(7)
	lo, hi := r.lo, r.hi
	// Keep the outgoing mark only during the transition; hidden mode has
	// no selectable signs outside the current record.
	if moving && s.readerSettings.Limit == 0 && s.readerSettings.Next == "hide" && idx > 0 && position < r.path.symbols[lo].x {
		lo = r.path.groups[idx-1].start
	}
	p.Clip(b.Min.X, b.Min.Y, b.Dx(), b.Dy(), func() {
		for i := lo; i < hi; i++ {
			item := r.path.symbols[i]
			offset := item.x - position
			x := cx + int(math.Round(offset*base))
			emphasis := max(0.0, 1.0-math.Abs(offset))
			edge := int(math.Round(base * item.width * (1 + 0.20*emphasis)))
			right := x + edge/2
			if layout == "strip" {
				edge = int(math.Round(base * (1 + 0.18*emphasis)))
				right = x + int(math.Ceil(base*item.stripRight()))
			}
			if right < b.Min.X-10 || x-edge/2 > b.Max.X+10 {
				continue
			}
			dim := item.group < idx || item.group > idx && s.readerSettings.Next == "dim"
			if layout == "strip" {
				s.drawStripItem(p, item, x, cy, edge, base, dim, scale)
			} else {
				s.drawRibbonItem(p, item, x, cy, edge, dim, scale)
			}
			if interactive && !(s.readerSettings.Next == "hide" && item.group != idx) {
				hit := image.Rect(x-edge/2, cy-edge/2-25, right, cy+edge/2+12).Intersect(b)
				if !hit.Empty() {
					g := st.Groups[item.group]
					p.Hot(hit.Min.X, hit.Min.Y, hit.Dx(), hit.Dy())
					s.hit(hit.Min.X, hit.Min.Y, hit.Dx(), hit.Dy(), func() { s.showSource(g) })
				}
			}
		}
		// The stationary marker makes the selected sign readable while the
		// sequence itself eases to the left on each new telemetry mark.
		y := min(b.Max.Y-scale.px(8), cy+int(base*0.93)+scale.px(10))
		p.Fill(cx-scale.px(18), y, scale.px(36), scale.px(3), stageRed)
	})
}
