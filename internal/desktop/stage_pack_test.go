package desktop

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestStagePackChoicePersistsAndDecodesOnlyActiveSprites(t *testing.T) {
	cache := &stageSpriteCache{}
	if got := (stageReaderSettings{}).iconPack(); got != "rallycrew" {
		t.Fatal(got)
	}
	settings := stageReaderSettings{Limit: 2}
	path := filepath.Join(t.TempDir(), "reader.json")
	var earlier [][]byte
	for _, pack := range []string{"rallycrew", "wrc", "dirt", "rbr"} {
		settings.Pack = pack
		if err := writeStageSettings(path, settings); err != nil {
			t.Fatal(err)
		}
		if got := readStageSettings(path).iconPack(); got != pack {
			t.Fatalf("выбрано %s, восстановлено %s", pack, got)
		}
		icon := cache.get(pack, "left-3")
		if icon.color == nil || icon.gray == nil || len(cache.icons) != 1 || cache.get(pack, "left-3").color != icon.color {
			t.Fatalf("кэш %s", pack)
		}
		for _, previous := range earlier {
			if bytes.Equal(previous, icon.color.Pix) {
				t.Fatalf("набор %s не изменил рисунок", pack)
			}
		}
		earlier = append(earlier, icon.color.Pix)
		if cache.get(pack, "../../secret").color != nil || len(cache.icons) != 1 {
			t.Fatal("неизвестный ID попал в кэш")
		}
	}
}
