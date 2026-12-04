package roadbook

import "strings"

// SignFor supplies a conservative fallback for demo calls and older hosts
// which send captions only. Imported files use the exact source tokens.
func SignFor(phrase string) string {
	phrase = strings.ToLower(strings.TrimSpace(phrase))
	if gap, next, ok := strings.Cut(phrase, " м — "); ok && distance(gap) {
		phrase = next
	}
	phrase = strings.TrimPrefix(phrase, "в ")
	words := strings.Fields(phrase)
	if len(words) >= 2 {
		grade := strings.TrimRight(words[1], ",")
		if words[0] == "левый" {
			return numberedTurn(grade + "_left").sign
		}
		if words[0] == "правый" {
			return numberedTurn(grade + "_right").sign
		}
	}
	if len(words) > 0 && distance(words[0]) {
		return "distance"
	}
	switch phrase {
	case "прямая", "разгон":
		return "straight"
	case "остановка", "остановка у знака", "торможение":
		return "slow"
	case "открывается", "выход шире":
		return "opens"
	}
	for _, dictionary := range []map[string]cue{manoeuvres, modifiers, prefixes} {
		for _, word := range dictionary {
			if strings.Trim(word.text, " ,") == phrase {
				return word.sign
			}
		}
	}
	return ""
}
