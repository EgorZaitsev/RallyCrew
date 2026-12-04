package roadbook

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	src := "\ufeff@author Тест\r\n# test\n20,3_left/long,foo_x\n5,into\n20,finish\n"
	got, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []Group{
		{Distance: 5, Commands: []string{"сразу"}, Signs: []string{""}, Extras: [][]string{nil}, Symbols: [][]Symbol{{{ID: "into", Role: "modifier"}}}},
		{Distance: 20, Commands: []string{"левый 3 длинный", "foo_x", "финиш"}, Signs: []string{"left-3", "", "finish"}, Extras: [][]string{nil, nil, nil}, Symbols: [][]Symbol{{{ID: "left-3"}, {ID: "long", Role: "modifier"}}, {{ID: "unknown"}}, {{ID: "finish"}}}},
	}
	want[0].CueUnits, want[0].CueStarts = []int{0}, []float64{5}
	want[1].CueUnits, want[1].CueStarts = []int{0, 1, 2}, []float64{20, 45, 70}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%#v", got)
	}
}
func TestMalformed(t *testing.T) {
	for _, bad := range []string{"oops,3_left", "3", "NaN,left", "2,,left", "3,hello.ogg", "\xff"} {
		_, err := Parse(strings.NewReader("# header\n" + bad))
		if err == nil || !strings.Contains(err.Error(), "2") {
			t.Fatal(bad, err)
		}
	}
}
