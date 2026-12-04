package desktop

import (
	"image"
	"math"
	"reflect"
	"strings"
	"time"

	"rallycrew/internal/deskclient"
	"rallycrew/internal/roadbook"
	"rallycrew/internal/winui"
)

type stageRibbonItem struct {
	roadbook.Symbol
	distance string
	x, width float64 // in main-sign widths
	group    int
}

type stageRibbonGroup struct{ start, focus, end int }
type stageRibbonPath struct {
	symbols []stageRibbonItem
	groups  []stageRibbonGroup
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

func stageRibbonPhrase(raw []roadbook.Symbol) []stageRibbonItem {
	var out []stageRibbonItem
	var meters []string
	primary := -1
	for _, sym := range raw {
		sym.Value = stageDigits(sym.Value)
		if sym.ID == "distance" && sym.Value != "" {
			meters = append(meters, sym.Value)
			continue
		}
		if _, ok := stageSignImages()[sym.ID]; !ok {
			sym.ID = "unknown"
			sym.Value = ""
		}
		if sym.Role != "modifier" && primary < 0 {
			primary = len(out)
		}
		out = append(out, stageRibbonItem{Symbol: sym})
	}
	badge := strings.Join(meters, " / ")
	if len(out) == 0 {
		id := "unknown"
		if badge != "" {
			id = "distance"
		}
		return []stageRibbonItem{{Symbol: roadbook.Symbol{ID: id}, distance: badge}}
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

func buildStageRibbon(groups []roadbook.Group) stageRibbonPath {
	var path stageRibbonPath
	x := 0.0
	for gi, g := range groups {
		record := stageRibbonGroup{start: len(path.symbols), focus: -1}
		for i := range g.Commands {
			var raw []roadbook.Symbol
			if len(g.Symbols) == 0 {
				raw = stageOldSymbols(g, i)
			} else if i < len(g.Symbols) {
				raw = g.Symbols[i]
			}
			for _, sym := range stageRibbonPhrase(raw) {
				sym.group = gi
				sym.width = 1
				if sym.Role == "modifier" {
					sym.width = 0.60
				}
				if sym.ID == "distance" {
					sym.width = 0.82
				}
				sym.x = x + sym.width/2
				if record.focus < 0 && sym.Role != "modifier" && sym.ID != "distance" {
					record.focus = len(path.symbols)
				}
				path.symbols = append(path.symbols, sym)
				x += sym.width + 0.12
			}
		}
		record.end = len(path.symbols)
		if record.focus < 0 {
			record.focus = record.start
		}
		path.groups = append(path.groups, record)
		x += 0.68 // an inter-record gap, even if a record ends with modifiers
	}
	return path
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
	motion                    stageRibbonMotion
}

func (r *stageRibbonState) refresh(st deskclient.State, idx int, mode string, now time.Time) {
	rebuild := len(st.Groups) != len(r.source)
	if !rebuild && len(st.Groups) > 0 && &r.source[0] != &st.Groups[0] {
		rebuild = !reflect.DeepEqual(r.source, st.Groups)
	}
	reset := rebuild || r.attempt != st.Attempt.ID || r.route != st.Route || r.direction != st.Direction
	if rebuild {
		r.path = buildStageRibbon(st.Groups)
	}
	r.source = st.Groups
	r.attempt, r.route, r.direction = st.Attempt.ID, st.Route, st.Direction
	group := r.path.groups[idx]
	if reset || idx != r.index {
		r.selected = group.focus
	}
	r.index = idx
	lo, hi := r.path.rangeFor(idx, mode)
	if r.selected < lo || r.selected >= hi {
		r.selected = group.focus
	}
	if group.start < group.end {
		r.motion.goTo(r.path.symbols[r.selected].x, now, !reset)
	}
}

func (s *Stage) moveRibbon(step int) {
	r := &s.ribbon
	if r.index < 0 || r.index >= len(r.path.groups) {
		return
	}
	lo, hi := r.path.rangeFor(r.index, s.readerSettings.Next)
	if hi <= lo {
		return
	}
	r.selected = min(hi-1, max(lo, r.selected+step))
	r.motion.goTo(r.path.symbols[r.selected].x, time.Now(), true)
}

func stageDrawRibbonItem(p *winui.Canvas, item stageRibbonItem, cx, cy, edge int, dim bool) {
	if item.ID == "distance" && item.distance != "" {
		badge := stageBadgeFor(item.distance, true, edge)
		badge.draw(p, cx, cy-badge.height/2, item.distance, dim)
		return
	}
	sign := stageSignImages()[item.ID]
	img := sign.color
	if dim {
		img = sign.gray
	}
	if img != nil {
		p.Image(cx-edge/2, cy-edge/2, edge, edge, img)
	} else {
		p.Fill(cx-edge/2, cy-edge/2, edge, edge, stagePanel)
		p.Text(cx-edge/4, cy-edge/3, edge*2/3, edge*3/4, edge*2/3, stageMono, 650, stageMuted, "?")
	}
	if item.distance != "" {
		badge := stageBadgeFor(item.distance, true, edge)
		badge.draw(p, cx, cy-edge/2-badge.height-5, item.distance, dim)
	}
	if item.Value != "" {
		badge := stageBadgeFor(item.Value, item.ID == "continues", edge)
		badge.draw(p, cx, cy+edge/2+4, item.Value, dim)
	}
}

// Both Win32 surfaces draw the same cached track on one UI thread. Only the
// main window registers clicks; a pinned overlay remains click-through.
func (s *Stage) drawRibbon(p *winui.Canvas, st deskclient.State, idx int, b image.Rectangle, interactive bool) {
	if idx < 0 || idx >= len(st.Groups) {
		return
	}
	now := time.Now()
	r := &s.ribbon
	r.refresh(st, idx, s.readerSettings.Next, now)
	group := r.path.groups[idx]
	if group.start >= group.end {
		return
	}
	position, moving := r.motion.position(now)
	if moving {
		p.Animate()
	}
	base := min(131.0, min(float64(b.Dy())*0.58, float64(b.Dx())/8.9))
	cx, cy := (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2+7
	lo, hi := r.path.rangeFor(idx, s.readerSettings.Next)
	// Keep the outgoing mark only during the transition; hidden mode has
	// no selectable signs outside the current record.
	if moving && s.readerSettings.Next == "hide" && idx > 0 && position < r.path.symbols[lo].x {
		lo = r.path.groups[idx-1].start
	}
	p.Clip(b.Min.X, b.Min.Y, b.Dx(), b.Dy(), func() {
		for i := lo; i < hi; i++ {
			item := r.path.symbols[i]
			offset := item.x - position
			x := cx + int(math.Round(offset*base))
			emphasis := max(0.0, 1.0-math.Abs(offset))
			edge := int(math.Round(base * item.width * (1 + 0.20*emphasis)))
			if x+edge/2 < b.Min.X-10 || x-edge/2 > b.Max.X+10 {
				continue
			}
			dim := item.group < idx || item.group > idx && s.readerSettings.Next == "dim"
			stageDrawRibbonItem(p, item, x, cy, edge, dim)
			if interactive && !(s.readerSettings.Next == "hide" && item.group != idx) {
				hit := image.Rect(x-edge/2, cy-edge/2-25, x+edge/2, cy+edge/2+12).Intersect(b)
				if !hit.Empty() {
					g := st.Groups[item.group]
					p.Hot(hit.Min.X, hit.Min.Y, hit.Dx(), hit.Dy())
					s.hit(hit.Min.X, hit.Min.Y, hit.Dx(), hit.Dy(), func() { s.showFull(g) })
				}
			}
		}
		// The stationary marker makes the selected sign readable while the
		// sequence itself eases to the left on each new telemetry mark.
		y := min(b.Max.Y-8, cy+int(base*0.66)+12)
		p.Fill(cx-18, y, 36, 3, stageRed)
	})
}
