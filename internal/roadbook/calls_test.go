package roadbook

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestSpokenCalls(t *testing.T) {
	for _, tc := range []struct {
		line string
		want []string
	}{
		{"3,100,6_left/over_small_crest/60/small_crest/50,4_right/over_dip", []string{"100 м — левый 6 через бугор", "60 м — бугор", "50 м — правый 4 через впадину"}},
		{"48,long_crest/continues/100,and/jump", []string{"длинный перегиб, продолжается 100 м", "и трамплин"}},
		{"2067,3_left/dont_cut/very_long/opens_to_6", []string{"левый 3, не резать, очень длинный, раскрывается до 6"}},
		{"100,5_right/tightens/short,3_left # short 3", []string{"правый 5, сужается", "короткий левый 3"}},
		{"50,into/keep_middle/over_crest/60", []string{"сразу держись середины через перегиб", "60 м"}},
		{"51,3_left/dont_cut/opens_to_6/logs_inside", []string{"левый 3, не резать, раскрывается до 6, брёвна внутри"}},
		{"52,50,custom_X/over_dip", []string{"50 м — custom_X через впадину"}},
		{"54,70,jump > Дословно: гребень / 50!", []string{"Дословно: гребень / 50!"}},
	} {
		g, err := Parse(strings.NewReader(tc.line))
		if err != nil || len(g) != 1 || !reflect.DeepEqual(g[0].Commands, tc.want) {
			t.Errorf("%s: got %#v, %v; want %q", tc.line, g, err, tc.want)
		}
	}
}

// Optional corpus validation against the user's separately downloaded book.
func TestRosebankFile(t *testing.T) {
	file := os.Getenv("RALLYCREW_TEST_ROSEBANK")
	if file == "" {
		t.Skip("set RALLYCREW_TEST_ROSEBANK to the original Rosebank Farm file")
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	groups, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 83 || groups[0].Distance != 3 || groups[len(groups)-1].Distance != 7070 {
		t.Fatal("unexpected Rosebank edition")
	}
	code := regexp.MustCompile(`[a-zA-Z_]`)
	for _, g := range groups {
		for _, c := range g.Commands {
			if code.MatchString(c) {
				t.Errorf("%.0f m: %s", g.Distance, c)
			}
		}
	}
}
