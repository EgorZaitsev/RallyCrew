package desktop

import (
	"context"
	"fmt"
	"image"
	"math"
	"strings"

	"rallycrew/internal/history"
	"rallycrew/internal/winui"
)

type stageResults struct {
	runs  []history.Run
	pair  [2]history.Run
	graph stageGraph
	page  int
}

func (s *Stage) loadResults() {
	s.loadResultsFor("")
}

func (s *Stage) loadResultsFor(finished string) {
	previous := s.results.pair
	preferredFirst, preferredSecond := previous[0].ID, previous[1].ID
	if finished != "" {
		preferredFirst, preferredSecond = finished, previous[0].ID
	}
	s.work(func(ctx context.Context) (func(), error) {
		rows, err := s.c.History(ctx)
		if err != nil {
			return nil, err
		}
		var first, second string
		for _, r := range rows {
			if r.Status == "finished" && (first == "" || r.ID == preferredFirst) {
				first = r.ID
			}
		}
		for _, r := range rows {
			if r.ID == first {
				for _, j := range stageMatches(rows, r) {
					if second == "" || rows[j].ID == preferredSecond {
						second = rows[j].ID
					}
				}
				break
			}
		}
		pair, err := s.fetchRuns(ctx, first, second)
		if err != nil {
			return nil, err
		}
		graph := stageBuildGraph(pair)
		return func() { s.results = stageResults{runs: rows, pair: pair, graph: graph} }, nil
	})
}

func (s *Stage) fetchRuns(ctx context.Context, first, second string) ([2]history.Run, error) {
	var pair [2]history.Run
	for i, id := range []string{first, second} {
		if id == "" {
			continue
		}
		r, err := s.c.Run(ctx, id)
		if err != nil {
			return pair, err
		}
		pair[i] = r
	}
	return pair, nil
}

func (s *Stage) selectRuns(first, second string) {
	s.work(func(ctx context.Context) (func(), error) {
		pair, err := s.fetchRuns(ctx, first, second)
		if err != nil {
			return nil, err
		}
		graph := stageBuildGraph(pair)
		return func() { s.results.pair = pair; s.results.graph = graph }, nil
	})
}

func (s *Stage) drawResults(p *winui.Canvas) {
	result := &s.results
	side := s.historyExtra()
	rows := s.historyRows()
	p.Text(38, 86, 700, 54, 44, stageDisplay, 700, stageIvory, "Результаты")
	s.button(p, 908+s.dx, 91, 154, 40, "Обновить", false, !s.busy && s.online, s.loadResults)
	if len(result.runs) == 0 {
		msg := "Пока нет сохранённых попыток."
		if s.busy {
			msg = "Загружаем историю…"
		}
		p.Text(38, 172, 979+s.dx, 60, 27, stageFont, 500, stageMuted, msg)
		return
	}
	p.Text(38, 159, 330, 25, 15, stageDisplay, 650, stageMuted, fmt.Sprintf("ИСТОРИЯ   /   %d", len(result.runs)))
	p.Fill(393+side, 158, 1, 512+s.dy, stageLine)
	pages := (len(result.runs) + rows - 1) / rows
	result.page = min(max(0, result.page), pages-1)
	first, second := result.pair[0], result.pair[1]
	for n := result.page * rows; n < min(len(result.runs), (result.page+1)*rows); n++ {
		r := result.runs[n]
		y := 195 + n%rows*66
		if r.ID == first.ID {
			p.Fill(38, y, 334+side, 62, stagePanel)
			p.Fill(38, y, 4, 62, stageRed)
		}
		if r.ID != first.ID && r.Status == "finished" && p.Hot(38, y, 334+side, 62) {
			p.Fill(38, y, 334+side, 62, stagePanel)
		}
		name := r.PilotName
		if name == "" {
			name = r.Pilot
		}
		p.Text(50, y+5, 200+side, 24, 18, stageFont, 600, stageIvory, name)
		value := stageStatus(r.Status)
		if r.Status == "finished" {
			value = stageClock(r.Time)
		}
		p.Text(251+side, y+6, 118, 22, 16, stageMono, 600, stageMuted, value)
		p.Text(50, y+35, 315+side, 23, 15, stageFont, 400, stageMuted, r.Route+" / "+r.Direction)
		if r.Status == "finished" && !s.busy && s.online {
			s.hit(38, y, 334+side, 62, func() {
				alternate := ""
				for _, j := range stageMatches(result.runs, r) {
					candidate := result.runs[j].ID
					if alternate == "" || candidate == first.ID {
						alternate = candidate
					}
				}
				s.selectRuns(r.ID, alternate)
			})
		}
	}
	s.button(p, 38, 615+s.dy, 75, 38, "←", false, result.page > 0, func() { result.page-- })
	p.Text(134+side/2, 624+s.dy, 113, 24, 17, stageMono, 500, stageMuted, fmt.Sprintf("%d / %d", result.page+1, pages))
	s.button(p, 290+side, 615+s.dy, 82, 38, "→", false, result.page+1 < pages, func() { result.page++ })
	if first.ID == "" {
		p.Text(422+side, 195, 617+s.dx-side, 85, 25, stageFont, 500, stageIvory, "Здесь появится сравнение завершённых попыток.")
		return
	}
	p.Text(420+side, 155, 638+s.dx-side, 40, 28, stageDisplay, 650, stageIvory, first.Route)
	p.Text(421+side, 199, 625+s.dx-side, 23, 16, stageFont, 450, stageMuted, first.Direction+" направление")
	for i, r := range result.pair {
		y := 234 + i*72
		color := uint32(stageRed)
		if i == 1 {
			color = stageIvory
		}
		if r.ID == "" {
			p.Text(441+side, y+8, 609+s.dx-side, 50, 17, stageFont, 450, stageMuted, "Для сравнения нужен второй финиш на этом участке в том же направлении.")
			continue
		}
		p.Fill(421+side, y+7, 7, 21, color)
		p.Text(441+side, y, 424+s.dx-side, 29, 21, stageFont, 600, stageIvory, r.PilotName)
		p.Text(869+s.dx, y, 190, 33, 23, stageMono, 600, color, stageClock(r.Time))
		meta := "Штурман " + r.NavigatorName + "  ·  Телеметрия"
		if r.Source == "official" {
			meta = "Штурман " + r.NavigatorName + "  ·  Итог из DR2  ·  Телеметрия " + stageClock(r.RawTime)
		}
		p.Text(441+side, y+33, 617+s.dx-side, 25, 15, stageFont, 400, stageMuted, meta)
	}
	if second.ID != "" {
		delta := second.Time - first.Time
		txt := "Результаты равны"
		if delta != 0 {
			txt = fmt.Sprintf("Разница   %s с", strings.ReplaceAll(fmt.Sprintf("%.3f", math.Abs(delta)), ".", ","))
		}
		p.Text(421+side, 376, 353+s.dx-side, 29, 21, stageDisplay, 650, stageIvory, txt)
		matches := stageMatches(result.runs, first)
		if len(matches) > 1 {
			s.button(p, 834+s.dx, 370, 228, 38, "Другой соперник →", false, !s.busy && s.online, func() {
				j := 0
				for i, k := range matches {
					if result.runs[k].ID == second.ID {
						j = (i + 1) % len(matches)
						break
					}
				}
				s.selectRuns(first.ID, result.runs[matches[j]].ID)
			})
		}
	}
	bounds := s.graphRect()
	if result.graph.bounds != bounds {
		result.graph = stageBuildGraphAt(result.pair, bounds)
	}
	result.graph.draw(p)
}

type stageGraph struct {
	bounds                image.Rectangle
	lines                 [2][]image.Point
	maxSpeed, maxDistance float64
}

// Leave space to the right of the final tick for its distance label.
const graphLeft, graphTop, graphWidth, graphHeight = 468, 453, 524, 163

func (g stageGraph) distanceX(meters float64) int {
	return g.bounds.Min.X + int(math.Round(max(0, meters)/g.maxDistance*float64(g.bounds.Dx())))
}

func stageBuildGraph(pair [2]history.Run) stageGraph {
	return stageBuildGraphAt(pair, (stageLayout{}).graphRect())
}

func stageBuildGraphAt(pair [2]history.Run, bounds image.Rectangle) stageGraph {
	g := stageGraph{bounds: bounds, maxSpeed: 20, maxDistance: 1}
	for _, r := range pair {
		for _, pt := range r.Points {
			g.maxSpeed = math.Max(g.maxSpeed, pt.Speed*3.6)
			g.maxDistance = math.Max(g.maxDistance, pt.Distance)
		}
	}
	g.maxSpeed = math.Ceil(g.maxSpeed/20) * 20
	for i, r := range pair {
		// Keep the min and max in source order for each pixel column.
		// This bounds redraw cost for long stages without hiding peaks.
		var col int = -1
		var first, last, low, high image.Point
		var lowIndex, highIndex int
		emit := func(pt image.Point) {
			line := g.lines[i]
			if len(line) == 0 || line[len(line)-1] != pt {
				g.lines[i] = append(line, pt)
			}
		}
		flush := func() {
			if col < 0 {
				return
			}
			emit(first)
			if lowIndex < highIndex {
				emit(low)
				emit(high)
			} else {
				emit(high)
				emit(low)
			}
			emit(last)
		}
		for j, pt := range r.Points {
			x := g.distanceX(pt.Distance)
			y := bounds.Max.Y - int(math.Round(max(0, pt.Speed)*3.6/g.maxSpeed*float64(bounds.Dy())))
			p := image.Pt(x, y)
			if col != x {
				flush()
				col = x
				first, low, high = p, p, p
				lowIndex, highIndex = j, j
			}
			if p.Y < low.Y {
				low, lowIndex = p, j
			}
			if p.Y > high.Y {
				high, highIndex = p, j
			}
			last = p
		}
		flush()
	}
	return g
}

func (g stageGraph) draw(p *winui.Canvas) {
	b := g.bounds
	p.Text(b.Min.X-47, b.Min.Y-34, 450, 24, 15, stageDisplay, 650, stageMuted, "СКОРОСТЬ, КМ/Ч")
	for i := 0; i <= 4; i++ {
		y := b.Max.Y - i*b.Dy()/4
		p.Fill(b.Min.X, y, b.Dx()+1, 1, stageLine)
		p.Text(b.Min.X-47, y-9, 43, 21, 14, stageMono, 450, stageMuted, fmt.Sprintf("%.0f", g.maxSpeed*float64(i)/4))
	}
	for j := 0; j < 3; j++ {
		distance := g.maxDistance * float64(j) / 2
		x := g.distanceX(distance)
		p.Fill(x, b.Max.Y, 1, 7, stageMuted)
		p.Text(x, b.Max.Y+16, 100, 23, 14, stageMono, 450, stageMuted, fmt.Sprintf("%.0f м", distance))
	}
	for i, line := range g.lines {
		color := uint32(stageRed)
		thickness := 3
		if i == 1 {
			color = stageIvory
			thickness = 1
		}
		if len(line) == 1 {
			p.Fill(line[0].X-2, line[0].Y-2, 5, 5, color)
		}
		for j := 1; j < len(line); j++ {
			a, b := line[j-1], line[j]
			p.Line(a.X, a.Y, b.X, b.Y, thickness, color)
		}
	}
	if len(g.lines[0])+len(g.lines[1]) == 0 {
		p.Text(b.Min.X+68, b.Min.Y+b.Dy()/3, b.Dx()-49, 48, 20, stageFont, 600, stageMuted, "Нет записанных отсчётов скорости.")
	}
}
