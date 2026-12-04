package roadbook

import "strings"

// Each audio cue has a spoken form and, where one is unambiguous, a sign.
// Qualifiers such as "inside" and "outside" remain in the caption.
type cue struct{ text, sign string }

var manoeuvres = map[string]cue{
	"crest": {"гребень", "crest"}, "small_crest": {"малый гребень", "crest"}, "big_crest": {"большой гребень", "crest"},
	"long_crest": {"длинный гребень", "crest"}, "jump": {"трамплин", "jump"}, "small_jump": {"малый трамплин", "jump"},
	"big_jump": {"большой трамплин", "jump"}, "jump_maybe": {"возможен трамплин", "jump"},
	"dip": {"впадина", "dip"}, "bumps": {"кочки", "bumps"},
	"hairpin_left": {"шпилька налево", "hairpin-left"}, "hairpin_right": {"шпилька направо", "hairpin-right"},
	"open_hairpin_left": {"открытая шпилька налево", "hairpin-left"}, "open_hairpin_right": {"открытая шпилька направо", "hairpin-right"},
	"left_acute": {"острая шпилька налево", "hairpin-left"}, "right_acute": {"острая шпилька направо", "hairpin-right"},
	"square_left": {"левый под прямым углом", "square-left"}, "square_right": {"правый под прямым углом", "square-right"},
	"flat_left": {"левый в полный газ", "flat-left"}, "flat_right": {"правый в полный газ", "flat-right"},
	"keep_left": {"держись левее", "keep-left"}, "keep_right": {"держись правее", "keep-right"},
	"keep_middle": {"держись середины", "straight"}, "go_straight": {"прямо", "straight"},
	"keep_in": {"держись внутри", ""}, "keep_out": {"держись снаружи", ""},
	"start": {"старт", "start"}, "finish": {"финиш", "finish"}, "bridge": {"мост", "bridge"},
	"junction": {"перекрёсток", "junction"}, "water_splash": {"брод", "water"}, "tunnel": {"тоннель", ""},
	"left_entry_chicane": {"шикана, вход слева", "chicane"}, "right_entry_chicane": {"шикана, вход справа", "chicane"},
	"logs": {"брёвна", "logs"}, "bales": {"тюки сена", ""}, "kinks": {"серия изгибов", ""},
	"tarmac": {"асфальт", ""}, "gravel": {"гравий", ""}, "cobble": {"брусчатка", ""},
	"snow": {"снег", ""}, "ice": {"лёд", "caution"}, "brake": {"торможение", "slow"},
}

// A leading comma marks a pause when the modifier follows another word.
var modifiers = map[string]cue{
	"over_small_crest": {"через малый гребень", "crest"}, "over_crest": {"через гребень", "crest"},
	"over_big_crest": {"через большой гребень", "crest"}, "over_double_crest": {"через двойной гребень", "crest"},
	"over_dip": {"через впадину", "dip"}, "over_bumps": {"по кочкам", "bumps"},
	"over_jump": {"через трамплин", "jump"}, "over_big_jump": {"через большой трамплин", "jump"},
	"over_double_jump": {"через двойной трамплин", "jump"}, "over_bridge": {"через мост", "bridge"},
	"over_narrow_bridge": {"через узкий мост", "bridge"},
	"short":              {"короткий", ""}, "long": {"длинный", ""}, "very_long": {"очень длинный", ""},
	"longlong": {"очень длинный", ""}, "extra_long": {"затяжной", ""}, "extraextra_long": {"особо затяжной", ""},
	"tightens": {", сужается", "tightens"}, "tightens_bad": {", резко сужается", "tightens"},
	"tightens_to_acute": {", сужается до острой шпильки", "tightens"},
	"opens":             {", раскрывается", "opens"}, "opens_to_flat": {", раскрывается до полного газа", "opens"},
	"narrows": {", дорога сужается", "narrows"}, "widens": {", дорога расширяется", ""},
	"dont_cut": {", не резать", "no-cut"}, "small_cut": {", слегка резать", "cut"},
	"cut": {", резать", "cut"}, "big_cut": {", сильно резать", "cut"},
	"logs_inside": {", брёвна внутри", "logs"}, "logs_outside": {", брёвна снаружи", "logs"},
	"rocks_inside": {", камни внутри", "rocks"}, "rocks_outside": {", камни снаружи", "rocks"},
	"through_logs": {"между брёвнами", "logs"}, "ditches_outside": {", канавы снаружи", "caution"},
	"tree_inside": {", дерево внутри", "caution"}, "tree_outside": {", дерево снаружи", "caution"},
	"maybe": {", возможно", ""}, "continues": {", продолжается", ""}, "flat": {", в полный газ", ""},
	"downhill": {"под уклон", ""}, "uphill": {"в подъём", ""}, "bad_camber": {", плохой уклон полотна", "caution"},
	"slippery": {", скользко", "caution"}, "deceptive": {", обманчивый", "caution"},
	"pass_junction": {"мимо перекрёстка", "junction"}, "through_gate": {"в ворота", ""},
	"through_narrow_gate": {"в узкие ворота", "narrows"}, "through_grid": {"через решётку", ""},
	"through_narrow_grid": {"через узкую решётку", "narrows"}, "around_bales": {"вокруг тюков", ""},
	"outtrack": {", вынос наружу", ""}, "early": {", рано", ""}, "late": {", поздно", ""},
}

var prefixes = map[string]cue{
	"into": {"сразу", ""}, "and": {"и", ""}, "then": {"затем", ""},
	"caution": {"внимание,", "caution"}, "double_caution": {"особое внимание,", "double-caution"}, "care": {"осторожно,", "caution"},
	"slow": {"медленно,", "slow"}, "turn": {"поворот", ""}, "unseen": {"закрытый", ""},
	"sudden": {"внезапный", ""},
}

// Some packs use the category in the audio cue name.
func canonical(raw string) string {
	token := strings.ToLower(raw)
	for _, prefix := range []string{"corner_", "detail_", "number_"} {
		if rest, ok := strings.CutPrefix(token, prefix); ok {
			return rest
		}
	}
	switch token {
	case "dont cut", "don't cut", "don't_cut", "do_not_cut":
		return "dont_cut"
	case "double caution":
		return "double_caution"
	case "water", "watersplash", "ford":
		return "water_splash"
	case "bump":
		return "bumps"
	}
	return token
}
