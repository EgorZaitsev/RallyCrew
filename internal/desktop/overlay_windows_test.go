package desktop

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"rallycrew/internal/roadbook"
	"rallycrew/internal/winui"
)

func TestOverlayIconScaleIsIndependentOfWindowPlacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reader.json")
	s := &Stage{settingsPath: path, readerSettings: readStageSettings(path)}
	if s.readerSettings.overlayScale() != 100 {
		t.Fatal("older profiles must use the default icon size")
	}
	bounds := winui.OverlayBounds{X: 20, Y: 40, Width: 380, Height: 370}
	s.readerSettings.Overlay = &bounds
	s.setOverlayScale(125)
	saved := readStageSettings(path)
	if saved.overlayScale() != 125 || saved.Overlay == nil || *saved.Overlay != bounds {
		t.Fatalf("unexpected saved settings: %+v", saved)
	}
	s.readerSettings.Overlay = &winui.OverlayBounds{Width: 970, Height: 110}
	if s.readerSettings.overlayScale() != 125 {
		t.Fatal("window dimensions changed icon size")
	}
}

func TestOverlayTextRegionsStayInsideFreeSizeWindow(t *testing.T) {
	for _, bounds := range []image.Rectangle{image.Rect(12, 30, 628, 201), image.Rect(12, 30, 204, 440), image.Rect(12, 4, 688, 84)} {
		now, previews := overlayTextRegions(bounds, 2)
		if now.Empty() || !now.In(bounds) {
			t.Fatalf("current call outside %v: %v", bounds, now)
		}
		for i, r := range previews {
			if r.Empty() || !r.In(bounds) || r.Overlaps(now) || i > 0 && r.Overlaps(previews[i-1]) {
				t.Fatalf("overlapping or clipped regions %v, %v", now, previews)
			}
		}
		if bounds.Dy() > 140 && len(previews) != 2 {
			t.Fatalf("expected both previews in %v", bounds)
		}
	}
}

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

func TestOverlayHistoryLeavesRoomForCurrentText(t *testing.T) {
	for _, tt := range []struct {
		w, h    int
		visible bool
	}{{299, 228, true}, {200, 370, true}, {180, 185, false}} {
		body := image.Rect(10, 30, 10+tt.w, 30+tt.h)
		card, rest := overlayHistoryRegions(body, image.Pt(135, 168))
		if card.Empty() == tt.visible || !rest.In(body) || rest.Empty() || card.Overlaps(rest) || !card.In(body) {
			t.Fatalf("bad history geometry for %v: %v, %v", body, card, rest)
		}
	}
}

func TestSignedLeadFollowsCarAndPersists(t *testing.T) {
	groups := []roadbook.Group{{Distance: 0}, {Distance: 100}, {Distance: 200}}
	s := Stage{cursor: stageCursor{manual: -1}, settingsPath: filepath.Join(t.TempDir(), "reader.json")}
	s.setLead(-1.5)
	if s.cursor.index(groups, 129, 20) != 0 || s.cursor.index(groups, 130, 20) != 1 || readStageSettings(s.settingsPath).Lead != -1.5 {
		t.Fatal("negative offset must delay the mark by 30 metres and survive restart")
	}
	s.setLead(1.5)
	if s.cursor.index(groups, 70, 20) != 1 || s.cursor.index(groups, 70, 0) != 0 || clampLead(-11) != -10 || clampLead(11) != 10 {
		t.Fatal("positive offset should advance a moving car only")
	}
}
