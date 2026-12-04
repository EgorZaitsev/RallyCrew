package roadbook

import "strings"

// Symbols are ordered within one spoken phrase. A distance attaches to this
// phrase's manoeuvre; the group distance remains the telemetry trigger.
type Symbol struct {
	ID    string `json:"id"`
	Value string `json:"value,omitempty"`
	Role  string `json:"role,omitempty"`
}

// Cues sharing a spoken category can carry a more precise picture in the HUD.
var hudIcons = map[string]string{
	"small_crest": "crest-small", "big_crest": "crest-big", "long_crest": "crest-long",
	"over_small_crest": "crest-small", "over_big_crest": "crest-big", "over_double_crest": "crest-double",
	"small_jump": "jump-small", "big_jump": "jump-big", "over_big_jump": "jump-big",
	"over_double_jump": "jump-double", "jump_maybe": "jump-maybe", "over_narrow_bridge": "bridge-narrows",
	"open_hairpin_left": "hairpin-left-opens", "open_hairpin_right": "hairpin-right-opens",
	"left_acute": "hairpin-left-acute", "right_acute": "hairpin-right-acute",
	"keep_in": "inside", "keep_out": "outside", "keep_middle": "middle",
	"left_entry_chicane": "chicane-keep-left", "right_entry_chicane": "chicane-keep-right",
	"small_cut": "cut-small", "big_cut": "cut-big",
	"logs_inside": "logs-inside", "logs_outside": "logs-outside", "rocks_inside": "rocks-inside", "rocks_outside": "rocks-outside",
	"tree_inside": "tree-inside", "tree_outside": "tree-outside", "ditches_outside": "ditch-outside",
	"tightens_bad": "tightens-sudden", "tightens_to_acute": "tightens-acute", "opens_to_flat": "opens-flat",
	"very_long": "very-long", "longlong": "very-long", "extra_long": "very-long-big", "extraextra_long": "very-long-double",
	"downhill": "down", "uphill": "up", "bad_camber": "camber", "deceptive": "deceptive", "slippery": "slippery",
	"through_gate": "gate", "through_narrow_gate": "gate-narrows", "through_grid": "grid", "through_narrow_grid": "grid-narrows",
	"around_bales": "bales", "unseen": "hidden", "ice": "ice",
}

func hudSymbol(token string, word cue, role string) Symbol {
	icon := hudIcons[token]
	if icon == "" {
		icon = word.sign
	}
	if icon == "" && word.text != "" {
		icon = token
	}
	if icon == "" {
		icon = "unknown"
	}
	s := Symbol{ID: icon, Role: role}
	if _, value, ok := strings.Cut(token, "_to_"); ok && distance(value) {
		s.Value = value
	}
	return s
}
