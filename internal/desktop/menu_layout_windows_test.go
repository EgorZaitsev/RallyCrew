package desktop

import (
	"image"
	"testing"
)

func TestServiceParkLayout(t *testing.T) {
	base := layoutMenu(1100, 720)
	if base.homeArt != image.Rect(411, 91, 1065, 582) || base.homeActions[0] != image.Rect(35, 604, 371, 696) ||
		base.formArt != image.Rect(35, 94, 470, 420) || base.formAction != image.Rect(501, 627, 1065, 687) {
		t.Fatal("baseline layout changed", base)
	}
	for _, viewport := range []image.Point{{1100, 720}, {1280, 720}, {2000, 720}, {1100, 900}, {1100, 1060}, {1100, 1956}} {
		l := layoutMenu(viewport.X, viewport.Y)
		bounds := image.Rectangle{Max: viewport}
		for _, r := range append(l.homeActions[:], l.homeArt, l.formArt, l.formCaption, l.udpButton, l.formAction) {
			if r.Empty() || !r.In(bounds) {
				t.Fatalf("%v: invalid rectangle %v", viewport, r)
			}
		}
		for i, r := range l.homeActions {
			if r.Overlaps(l.homeArt) || (i > 0 && r.Overlaps(l.homeActions[i-1])) {
				t.Fatalf("%v: menu overlap %v", viewport, r)
			}
		}
		if l.formArt.Overlaps(l.formCaption) || l.udpButton.Overlaps(l.formCaption) || l.formAction.Overlaps(l.udpButton) {
			t.Fatalf("%v: form overlap", viewport)
		}
		lastFieldBottom := l.fieldY + 3*l.fieldStep + 76
		if lastFieldBottom > l.noticeY || l.noticeY+72 > l.formAction.Min.Y {
			t.Fatalf("%v: form controls overlap the notice", viewport)
		}
	}
}

func TestMenuPosterKeepsAspectRatio(t *testing.T) {
	source := image.Rect(0, 0, 1448, 1086)
	for _, view := range []image.Point{{654, 491}, {900, 360}, {430, 590}, {1030, 772}} {
		crop := posterCrop(source, view.X, view.Y)
		if crop.Empty() || !crop.In(source) || absMenu(crop.Dx()*view.Y-crop.Dy()*view.X) > max(view.X, view.Y) {
			t.Fatalf("bad aspect or bounds: %v for %v", crop, view)
		}
	}
}

func absMenu(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
