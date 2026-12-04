package roadbook

import (
	"fmt"
	"path"
	"strings"
)

// Commas and slashes in static ZTMZ files both separate spoken tokens.
// Neither reliably marks a complete instruction. A number between two
// manoeuvres is a spoken distance, not another telemetry trigger.
type spokenCall struct {
	text, sign string
	extras     []string
	symbols    []Symbol
}

func numberedTurn(token string) cue {
	grade, side, ok := strings.Cut(token, "_")
	if !ok || len(grade) != 1 || grade[0] < '1' || grade[0] > '6' {
		return cue{}
	}
	switch side {
	case "left":
		return cue{"левый " + grade, side + "-" + grade}
	case "right":
		return cue{"правый " + grade, side + "-" + grade}
	}
	return cue{}
}

func distance(token string) bool {
	if token == "" {
		return false
	}
	for _, r := range token {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func spokenModifier(token string) cue {
	stem, grade, ok := strings.Cut(token, "_to_")
	if ok && len(grade) == 1 && grade[0] >= '1' && grade[0] <= '6' {
		switch stem {
		case "tightens":
			return cue{", сужается до " + grade, "tightens"}
		case "opens":
			return cue{", раскрывается до " + grade, "opens"}
		}
	}
	return modifiers[token]
}

func spokenCalls(fields []string) ([]spokenCall, error) {
	var tokens []string
	for _, field := range fields {
		token := strings.TrimSpace(field)
		if token == "" {
			return nil, fmt.Errorf("пустая команда или модификатор")
		}
		switch strings.ToLower(path.Ext(token)) {
		case ".mp3", ".ogg", ".wav", ".flac", ".m4a", ".opus":
			return nil, fmt.Errorf("ссылка на аудио %q: выберите стенограмму с текстовыми командами", token)
		}
		tokens = append(tokens, token)
	}
	var calls []spokenCall
	var primary string
	var extras []string
	var hasManoeuvre bool
	var separateNextModifier bool
	var symbols []Symbol
	var gap string
	var lead, body strings.Builder
	flush := func() {
		phrase := strings.TrimSuffix(strings.TrimSpace(lead.String()+" "+body.String()), ",")
		if gap != "" {
			if phrase != "" {
				phrase = gap + " — " + phrase
			} else {
				phrase = gap
			}
		}
		if phrase != "" {
			if !hasManoeuvre {
				if len(extras) > 0 {
					primary, extras = extras[0], extras[1:]
					if len(extras) == 0 {
						extras = nil
					}
				} else if phrase == gap {
					primary = "distance"
				}
			}
			calls = append(calls, spokenCall{text: phrase, sign: primary, extras: extras, symbols: symbols})
		}
		gap = ""
		primary, extras, hasManoeuvre = "", nil, false
		separateNextModifier = false
		symbols = nil
		lead.Reset()
		body.Reset()
	}
	for i := 0; i < len(tokens); i++ {
		raw := tokens[i]
		token := canonical(raw)
		if distance(token) {
			flush()
			gap = token + " м"
			symbols = append(symbols, Symbol{ID: "distance", Value: token})
			continue
		}
		prefix := prefixes[token]
		if i+1 < len(tokens) && (token == "short" || token == "early" || token == "late") {
			next := canonical(tokens[i+1])
			if numberedTurn(next).text != "" || manoeuvres[next].text != "" {
				prefix = cue{text: strings.TrimLeft(modifiers[token].text, ", ")}
			}
		}
		if prefix.text != "" {
			if body.Len() > 0 {
				flush()
			}
			if lead.Len() > 0 {
				lead.WriteByte(' ')
			}
			lead.WriteString(prefix.text)
			symbols = append(symbols, hudSymbol(token, prefix, "modifier"))
			if prefix.sign != "" {
				extras = append(extras, prefix.sign)
			}
			continue
		}
		mod := spokenModifier(token)
		modValue := ""
		if token == "continues" && i+1 < len(tokens) && distance(canonical(tokens[i+1])) {
			i++
			modValue = canonical(tokens[i])
			mod.text += " " + modValue + " м"
		}
		if mod.text != "" {
			ownClause := strings.HasPrefix(mod.text, ", ")
			if body.Len() == 0 {
				mod.text = strings.TrimPrefix(mod.text, ", ")
			} else if !ownClause && separateNextModifier {
				body.WriteString(", ")
			} else if !ownClause {
				body.WriteByte(' ')
			}
			separateNextModifier = ownClause
			body.WriteString(mod.text)
			sym := hudSymbol(token, mod, "modifier")
			if modValue != "" {
				sym.Value = modValue
			}
			symbols = append(symbols, sym)
			if mod.sign != "" {
				extras = append(extras, mod.sign)
			}
			continue
		}
		if body.Len() > 0 {
			flush()
		}
		word := numberedTurn(token)
		if word.text == "" {
			word = manoeuvres[token]
		}
		symbols = append(symbols, hudSymbol(token, word, ""))
		if word.text == "" {
			word.text = raw // Preserve the author's spelling for unknown commands.
		}
		primary, hasManoeuvre = word.sign, true
		body.WriteString(word.text)
	}
	flush()
	return calls, nil
}
