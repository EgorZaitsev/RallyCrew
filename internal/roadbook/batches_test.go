package roadbook

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestRosebankBatchesAdvanceBeforeNextRecordedMark(t *testing.T) {
	raw, err := Parse(strings.NewReader("3,100,6_left/over_small_crest/60/small_crest/50,4_right/over_dip\n172,70,3_left/over_crest"))
	if err != nil {
		t.Fatal(err)
	}
	one := Batches(raw, 1)
	if len(one) != 4 {
		t.Fatal(one)
	}
	wantStarts := []float64{3, 3 + 169*100.0/210, 3 + 169*160.0/210, 172}
	for i, g := range one {
		if math.Abs(g.Distance-wantStarts[i]) > 1e-8 || len(g.Commands) != 1 {
			t.Errorf("batch %d at %g, want %g: %q", i, g.Distance, wantStarts[i], g.Commands)
		}
		if len(Preview(one, i, 1)) != 1 {
			t.Fatal("one-call setting showed a second call")
		}
	}
	two := Batches(raw, 2)
	if len(two) != 3 || len(two[0].Commands) != 2 || two[1].Distance != one[2].Distance || len(raw[0].Commands) != 3 {
		t.Fatal(two)
	}
	if got := Preview(two, 1, 2); len(got) != 2 || got[1].Distance != 172 {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(Batches(raw, 0), raw) {
		t.Fatal("unlimited changed original book")
	}
}

func TestShortBatchesKeepWarningsAndPartialPreviewAligned(t *testing.T) {
	legacy := []Group{{Distance: 0, Commands: []string{"старт"}}, {Distance: 20,
		Commands: []string{"левый 3", "не резать", "правый 5", "гребень"}, Signs: []string{"left-3", "no-cut", "right-5", "crest"},
		Symbols: [][]Symbol{{{ID: "left-3"}}, {{ID: "no-cut", Role: "modifier"}}, {{ID: "right-5"}}, {{ID: "crest"}}},
	}}
	b := Batches(legacy, 2)
	if len(b) != 3 || len(b[1].Commands) != 3 || !reflect.DeepEqual(b[1].CueUnits, []int{0, 2}) || b[2].Distance != 70 {
		t.Fatal(b)
	}
	preview := Preview(b, 0, 2)
	if len(preview) != 2 || !reflect.DeepEqual(preview[1].Commands, []string{"левый 3", "не резать"}) || len(preview[1].Symbols) != 2 || len(preview[1].Signs) != 2 {
		t.Fatal(preview)
	}
	if len(legacy[1].Commands) != 4 || legacy[1].CueUnits != nil || b[1].CueStarts[0] != b[1].CueStarts[1] {
		t.Fatal("book mutated or warning separated")
	}
}
