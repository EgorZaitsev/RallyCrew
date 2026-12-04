package roadbook

import (
	"math"
	"strconv"
)

// Keep qualifiers in the same display unit as their manoeuvre. A book can
// also contain a mark consisting entirely of warnings or spoken distances.
func unitStarts(g Group) []int {
	var units []int
	for i := range g.Commands {
		isMain := true // Legacy hosts can send only the caption.
		if i < len(g.Symbols) && len(g.Symbols[i]) != 0 {
			isMain = false
			for _, s := range g.Symbols[i] {
				if s.Role != "modifier" && s.ID != "distance" {
					isMain = true
					break
				}
			}
		}
		if isMain {
			units = append(units, i)
		}
	}
	if len(units) > 0 {
		units[0] = 0 // include any leading qualifiers
		return units
	}
	for i := range g.Commands {
		units = append(units, i)
	}
	return units
}

func spokenGap(g Group, from, to int) float64 {
	for _, phrase := range portion(g.Symbols, from, to) {
		for _, s := range phrase {
			if s.ID == "distance" {
				if meters, err := strconv.ParseUint(s.Value, 10, 32); err == nil && meters > 0 {
					return float64(meters)
				}
			}
		}
	}
	return 0
}

func unitEnd(units []int, i, phrases int) int {
	if i < len(units) {
		return units[i]
	}
	return phrases
}

// Only the first call in a file record has an authored trigger. Fit the
// relative spoken distances inside the interval to the next recorded mark;
// if the script gives no distances, space the calls evenly. On the last
// record use the given gaps or a 25 m reading interval.
func withCues(g Group, next float64, useSpokenGaps bool) Group {
	g.CueUnits = unitStarts(g)
	g.CueStarts = make([]float64, len(g.Commands))
	weights := make([]float64, len(g.CueUnits))
	var known int
	var sum float64
	for i, from := range g.CueUnits {
		if useSpokenGaps {
			weights[i] = spokenGap(g, from, unitEnd(g.CueUnits, i+1, len(g.Commands)))
		}
		if weights[i] > 0 {
			known++
			sum += weights[i]
		}
	}
	fallback := 25.0
	if known > 0 {
		fallback = sum / float64(known)
	}
	total := sum + float64(len(weights)-known)*fallback
	progress := 0.0
	for i, from := range g.CueUnits {
		start := g.Distance + progress
		if next > g.Distance {
			start = g.Distance + (next-g.Distance)*(progress/total)
			start = min(start, math.Nextafter(next, g.Distance))
		}
		for j := from; j < unitEnd(g.CueUnits, i+1, len(g.Commands)); j++ {
			g.CueStarts[j] = start
		}
		if weights[i] > 0 {
			progress += weights[i]
		} else {
			progress += fallback
		}
	}
	return g
}

func nextMark(groups []Group, i int) float64 {
	if i+1 < len(groups) {
		return groups[i+1].Distance
	}
	return 0
}

func prepareCues(groups []Group) {
	for i, g := range groups {
		groups[i] = withCues(g, nextMark(groups, i), true)
	}
}

// Optional symbol fields can be absent or shorter on older clients.
func portion[T any](s []T, from, to int) []T {
	return s[min(from, len(s)):min(to, len(s))]
}

func sliceUnits(g Group, from, to int) Group {
	first, last := g.CueUnits[from], unitEnd(g.CueUnits, to, len(g.Commands))
	units := make([]int, to-from)
	for i := range units {
		units[i] = g.CueUnits[from+i] - first
	}
	return Group{Distance: g.CueStarts[first], Commands: g.Commands[first:last], Signs: portion(g.Signs, first, last),
		Extras: portion(g.Extras, first, last), Symbols: portion(g.Symbols, first, last), CueStarts: g.CueStarts[first:last], CueUnits: units}
}

func validCues(g Group) bool {
	if len(g.CueStarts) != len(g.Commands) || len(g.CueStarts) == 0 || g.CueStarts[0] != g.Distance || len(g.CueUnits) == 0 || g.CueUnits[0] != 0 {
		return false
	}
	for i, offset := range g.CueUnits {
		if offset < 0 || offset >= len(g.Commands) || (i > 0 && offset <= g.CueUnits[i-1]) {
			return false
		}
	}
	return true
}

// Batches is a local reading view. It never moves the next file mark or
// changes the synchronized book used by other participants.
func Batches(groups []Group, limit int) []Group {
	if limit <= 0 {
		return groups
	}
	var result []Group
	for i, g := range groups {
		if !validCues(g) {
			g = withCues(g, nextMark(groups, i), false)
		}
		for from := 0; from < len(g.CueUnits); from += limit {
			result = append(result, sliceUnits(g, from, min(from+limit, len(g.CueUnits))))
		}
	}
	return result
}

// Preview fits the current page and up to two following records into the
// same command budget. Slicing a preview never consumes the hidden commands.
func Preview(groups []Group, idx, limit int) []Group {
	if idx < 0 || idx >= len(groups) {
		return nil
	}
	window := groups[idx:min(idx+3, len(groups))]
	if limit <= 0 {
		return window
	}
	var shown []Group
	for _, g := range window {
		count := len(g.CueUnits)
		if count > limit {
			g = sliceUnits(g, 0, limit)
		}
		shown = append(shown, g)
		limit -= count
		if limit <= 0 {
			break
		}
	}
	return shown
}
