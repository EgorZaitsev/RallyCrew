package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"rallycrew/internal/winui"
)

func TestOverlayPlacementReaderPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reader.json")
	if err := os.WriteFile(path, []byte(`{"mode":"hybrid","pack":"rbr","next":"hide","limit":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	old := readStageSettings(path)
	if old.Overlay != nil {
		t.Fatalf("unexpected placement for older preferences: %+v", old.Overlay)
	}
	placement := winui.OverlayBounds{X: -1400, Y: 163, Width: 720, Height: 238}
	updated := old
	updated.Overlay = &placement
	if err := writeStageSettings(path, updated); err != nil {
		t.Fatal(err)
	}
	got := readStageSettings(path)
	if got.Overlay == nil || *got.Overlay != placement {
		t.Fatalf("restored overlay: %+v", got.Overlay)
	}
	got.Overlay = nil
	if got != old {
		t.Errorf("reader preferences after resizing: %+v; previously %+v", got, old)
	}
}
