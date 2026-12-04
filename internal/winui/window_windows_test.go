package winui

import "testing"

func TestViewportMapsMouseAcrossResizes(t *testing.T) {
	for _, tt := range []struct{ width, height, x, y, left, top int }{
		{1100, 720, 550, 360, 0, 0},
		{1400, 720, 700, 360, 150, 0},
		{550, 600, 275, 300, 0, 120},
	} {
		v := fit(tt.width, tt.height)
		x, y, ok := v.logical(tt.x, tt.y)
		if !ok || x != 550 || y != 360 || v.left != tt.left || v.top != tt.top {
			t.Errorf("%+v => %v %v %v, viewport %+v", tt, x, y, ok, v)
		}
		if _, _, ok := v.logical(v.left-1, v.top); ok {
			t.Error("letterbox click accepted")
		}
	}
	if _, _, ok := fit(0, 0).logical(0, 0); ok {
		t.Error("minimized click accepted")
	}
}
