package roadbook

import (
	"archive/zip"
	"bufio"
	"bytes"
	"image/png"
	"io"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"rallycrew/internal/webui"
)

func TestSignsFollowEachSpokenPhrase(t *testing.T) {
	tests := []struct {
		source string
		signs  []string
		extras [][]string
	}{
		{"3,100,6_left/over_small_crest/60/small_crest/50,4_right/over_dip", []string{"left-6", "crest", "right-4"}, [][]string{{"crest"}, nil, {"dip"}}},
		{"2644,4_right/tightens,into/keep_middle/over_crest,caution,3_left/long/dont_cut", []string{"right-4", "straight", "left-3"}, [][]string{{"tightens"}, {"crest"}, {"caution", "no-cut"}}},
		{"15,double_caution,3_right/rocks_inside/tightens_to_1", []string{"right-3"}, [][]string{{"double-caution", "rocks", "tightens"}}},
		{"1,dont_cut\n1,40\n1,X_unknown/over_dip\n1,6_left > Текст автора", []string{"no-cut", "distance", "", ""}, [][]string{nil, nil, {"dip"}, nil}},
	}
	for _, tt := range tests {
		g, err := Parse(strings.NewReader(tt.source))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g[0].Signs, tt.signs) || !reflect.DeepEqual(g[0].Extras, tt.extras) {
			t.Errorf("%s: signs=%q extras=%q", tt.source, g[0].Signs, g[0].Extras)
		}
	}
}

func TestSignResources(t *testing.T) {
	check := func(id string) {
		if id == "" {
			return
		}
		b, err := webui.Files.ReadFile("static/signs/" + id + ".png")
		if err != nil {
			t.Fatal(id, err)
		}
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
			t.Fatal(id, err)
		}
	}
	for _, dictionary := range []map[string]cue{manoeuvres, modifiers, prefixes} {
		for token, word := range dictionary {
			check(word.sign)
			check(hudSymbol(token, word, "").ID)
		}
	}
	for _, grade := range []string{"1", "2", "3", "4", "5", "6"} {
		for _, side := range []string{"left", "right"} {
			check(numberedTurn(grade + "_" + side).sign)
		}
	}
	check("distance")
	check("unknown")
	for _, g := range Demo() {
		for _, phrase := range g.Symbols {
			for _, s := range phrase {
				if s.ID == "" {
					t.Fatal(g)
				}
				check(s.ID)
			}
		}
	}
}

// Optional audit of the upstream script collection. Dynamic scripts have
// a different trigger model and are explicitly excluded by the importer.
func TestStaticBookCorpus(t *testing.T) {
	path := os.Getenv("RALLYCREW_TEST_BOOKS_ZIP")
	if path == "" {
		t.Skip("set RALLYCREW_TEST_BOOKS_ZIP to the upstream book archive")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	identifier := regexp.MustCompile(`[a-zA-Z_]`)
	books, marks, invalid := 0, 0, 0
	for _, file := range z.File {
		if !strings.HasSuffix(file.Name, ".pacenote") {
			continue
		}
		f, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		groups, err := Parse(bytes.NewReader(raw))
		if err != nil {
			if strings.Contains(err.Error(), "нужна статическая") {
				continue
			}
			// This edition of Borysik has a row starting with a comma.
			// Guessing its missing telemetry trigger would mistime that call.
			if strings.HasSuffix(file.Name, "Borysik.pacenote") && strings.Contains(err.Error(), "некорректная отметка дистанции \"\"") {
				invalid++
				continue
			}
			t.Errorf("%s: %v", file.Name, err)
			continue
		}
		books++
		marks += len(groups)
		scanner := bufio.NewScanner(bytes.NewReader(raw))
		hasLiteral := false
		for scanner.Scan() {
			line, _, _ := strings.Cut(scanner.Text(), "#")
			if strings.Contains(line, ">") {
				hasLiteral = true
				break
			}
		}
		if hasLiteral {
			continue
		} // Author-provided captions can be in any language.
		for _, g := range groups {
			for i, cmd := range g.Commands {
				if identifier.MatchString(cmd) {
					t.Errorf("%s %.0f: %s", file.Name, g.Distance, cmd)
					break
				}
				for _, sym := range g.Symbols[i] {
					if sym.ID == "" || sym.ID == "unknown" {
						t.Errorf("%s %.0f: missing HUD symbol for %q", file.Name, g.Distance, cmd)
					}
				}
			}
		}
	}
	if books == 0 {
		t.Fatal("no static books in corpus")
	}
	t.Logf("%d static books, %d marks; rejected %d with missing trigger", books, marks, invalid)
}
