package roadbook

import (
	"reflect"
	"strings"
	"testing"
)

func TestHUDKeepsDistanceSeverityAndWarningsInSourceOrder(t *testing.T) {
	tests := []struct {
		line string
		want [][]Symbol
	}{
		{"3,100,6_left/over_small_crest/60/small_crest/50,4_right/over_dip", [][]Symbol{
			{{"distance", "100", ""}, {"left-6", "", ""}, {"crest-small", "", "modifier"}},
			{{"distance", "60", ""}, {"crest-small", "", ""}},
			{{"distance", "50", ""}, {"right-4", "", ""}, {"dip", "", "modifier"}},
		}},
		{"4,into,caution,5_right/dont_cut/rocks_outside/tightens_to_2", [][]Symbol{{
			{"into", "", "modifier"}, {"caution", "", "modifier"}, {"right-5", "", ""}, {"no-cut", "", "modifier"}, {"rocks-outside", "", "modifier"}, {"tightens", "2", "modifier"},
		}}},
		{"7,long_crest/continues/100,and/jump", [][]Symbol{{{"crest-long", "", ""}, {"continues", "100", "modifier"}}, {{"and", "", "modifier"}, {"jump", "", ""}}}},
		{"10,30,water_splash/over_jump,into/double_caution/bridge/over_dip", [][]Symbol{{{"distance", "30", ""}, {"water", "", ""}, {"jump", "", "modifier"}}, {{"into", "", "modifier"}, {"double-caution", "", "modifier"}, {"bridge", "", ""}, {"dip", "", "modifier"}}}},
		{"7,AVeryNewCue\n7,3_left > Буквальная ремарка", [][]Symbol{{{"unknown", "", ""}}, {{"unknown", "", ""}}}},
	}
	for _, tt := range tests {
		g, err := Parse(strings.NewReader(tt.line))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g[0].Symbols, tt.want) {
			t.Errorf("%s: %#v", tt.line, g[0].Symbols)
		}
	}
}
