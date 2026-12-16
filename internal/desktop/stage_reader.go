package desktop

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"rallycrew/internal/history"
	"rallycrew/internal/roadbook"
)

type stageCursor struct {
	manual int // -1 follows the car
	lead   float64
}

func clampLead(v float64) float64 {
	return max(-10, min(10, math.Round(v*2)/2))
}

func (c stageCursor) index(groups []roadbook.Group, distance, speed float64) int {
	if len(groups) == 0 {
		return -1
	}
	if c.manual >= 0 {
		return min(c.manual, len(groups)-1)
	}
	target := distance + c.lead*speed
	return max(0, sort.Search(len(groups), func(i int) bool { return groups[i].Distance > target })-1)
}

func (c *stageCursor) step(n int, groups []roadbook.Group, distance, speed float64) {
	next := c.index(groups, distance, speed) + n
	if next >= 0 && next < len(groups) {
		c.manual = next
	}
}

var (
	stageTurnWords      = regexp.MustCompile(`^((левый|правый) [1-6]|(открытая )?шпилька (налево|направо)) `)
	stageModifierWords  = regexp.MustCompile(`^(очень длинный|длинный|закрытый|медленно|поворот|через (бугор|перегиб|(малый )?гребень)|бугор|малый гребень|через впадину|через мост|по кочкам|кочки|не резать|слегка резать|сужается до [1-6]|сужается|открывается|раскрывается|выход шире) `)
	stageDistancePrefix = regexp.MustCompile(`^[0-9]+ м [—–-] `)
	stageSeparators     = strings.NewReplacer(",", " ", "·", " ")
)

// Show a sign only when the entire call consists of one turn and known modifiers.
// The original text still supplies its severity, modifiers and call order.
func stageTurn(commands []string) int {
	var words []string
	for _, phrase := range commands {
		body := stageDistancePrefix.ReplaceAllString(strings.TrimSpace(phrase), "")
		words = append(words, strings.Fields(stageSeparators.Replace(strings.ToLower(body)))...)
	}
	if len(words) == 0 {
		return 0
	}
	remaining := strings.Join(words, " ") + " "
	direction := 0
	for remaining != "" {
		if modifier := stageModifierWords.FindString(remaining); modifier != "" {
			remaining = remaining[len(modifier):]
			continue
		}
		turn := stageTurnWords.FindString(remaining)
		if turn == "" || direction != 0 {
			return 0
		}
		direction = 1
		if strings.HasPrefix(turn, "левый ") || strings.HasSuffix(turn, " налево ") {
			direction = -1
		}
		remaining = remaining[len(turn):]
	}
	return direction
}

func stageClock(v float64) string {
	ms := int64(math.Round(v * 1000))
	return fmt.Sprintf("%d:%02d,%03d", ms/60000, ms/1000%60, ms%1000)
}

func stageOfficial(value string) (*float64, error) {
	value = strings.ReplaceAll(strings.TrimSpace(value), ",", ".")
	if value == "" {
		return nil, nil
	}
	errorTime := errors.New("Введите положительное время в секундах или в формате 1:12,345.")
	minutes, seconds, hasMinutes := strings.Cut(value, ":")
	total := 0.0
	if hasMinutes {
		m, err := strconv.ParseUint(minutes, 10, 32)
		if err != nil {
			return nil, errorTime
		}
		total = float64(m) * 60
	} else {
		seconds = value
	}
	sec, err := strconv.ParseFloat(seconds, 64)
	if err != nil || math.IsNaN(sec) || math.IsInf(sec, 0) || sec < 0 || hasMinutes && sec >= 60 {
		return nil, errorTime
	}
	total += sec
	if total <= 0 || total*1000 >= math.MaxInt64 {
		return nil, errorTime
	}
	return &total, nil
}

func stageMatches(runs []history.Run, first history.Run) []int {
	var matches []int
	for i, run := range runs {
		if run.ID != first.ID && first.Status == "finished" && run.Status == "finished" && run.Route == first.Route && run.Direction == first.Direction {
			matches = append(matches, i)
		}
	}
	return matches
}
