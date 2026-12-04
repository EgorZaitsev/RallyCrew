// Package roadbook reads user-supplied, static ZTMZ .pacenote scripts.
package roadbook

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Group struct {
	Distance  float64    `json:"distance"`
	Commands  []string   `json:"commands"`
	Signs     []string   `json:"signs,omitempty"`
	Extras    [][]string `json:"extras,omitempty"`
	Symbols   [][]Symbol `json:"symbols,omitempty"`
	CueUnits  []int      `json:"cueUnits,omitempty"`  // first phrase of each indivisible call
	CueStarts []float64  `json:"cueStarts,omitempty"` // estimated display distance per phrase
}

var separators = strings.NewReplacer(":", ",", "/", ",")

func (g *Group) add(call spokenCall) {
	g.Commands = append(g.Commands, call.text)
	g.Signs = append(g.Signs, call.sign)
	g.Extras = append(g.Extras, call.extras)
	g.Symbols = append(g.Symbols, call.symbols)
}

// Parse retains source order within each distance. ScriptReader.cs and
// PacenoteRecord.cs allow comments, @flags, modifiers and literal text after >.
// Track and direction are selected by the host; El Rodeo contains neither field.
func Parse(r io.Reader) ([]Group, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), 256*1024)
	marks := map[float64]*Group{}
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if !utf8.ValidString(line) {
			return nil, fmt.Errorf("строка %d: требуется текст UTF-8", lineNo)
		}
		if lineNo == 1 {
			line = strings.TrimPrefix(line, "\uFEFF")
		}
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "@") {
			if strings.EqualFold(strings.Fields(line)[0], "@dynamic") {
				return nil, fmt.Errorf("строка %d: для импорта нужна статическая стенограмма", lineNo)
			}
			continue
		}
		fields, raw, _ := strings.Cut(line, ">")
		// In the published books a slash can also follow the trigger distance,
		// and a final slash occasionally trails the last audio cue.
		fields = strings.TrimSuffix(strings.TrimSpace(fields), "/")
		parts := strings.Split(separators.Replace(fields), ",")
		meters, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(meters) || math.IsInf(meters, 0) || meters < 0 {
			return nil, fmt.Errorf("строка %d: некорректная отметка дистанции %q", lineNo, parts[0])
		}
		group := marks[meters]
		if group == nil {
			group = &Group{Distance: meters}
			marks[meters] = group
		}
		if raw = strings.TrimSpace(raw); raw != "" {
			group.add(spokenCall{text: raw, symbols: []Symbol{{ID: "unknown"}}})
			continue
		}
		if len(parts) < 2 {
			return nil, fmt.Errorf("строка %d: после дистанции ожидается команда", lineNo)
		}
		calls, err := spokenCalls(parts[1:])
		if err != nil {
			return nil, fmt.Errorf("строка %d: %w", lineNo, err)
		}
		for _, call := range calls {
			group.add(call)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("строка %d: %w", lineNo+1, err)
	}
	if len(marks) == 0 {
		return nil, fmt.Errorf("в файле нет команд стенограммы")
	}
	groups := make([]Group, 0, len(marks))
	for _, group := range marks {
		groups = append(groups, *group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Distance < groups[j].Distance })
	prepareCues(groups)
	return groups, nil
}
