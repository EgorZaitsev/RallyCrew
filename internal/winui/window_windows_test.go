package winui

import "testing"

func TestViewportUsesWholeClientAndMapsMouseAcrossResizes(t *testing.T) {
	for _, tt := range []struct{ width, height, dpi, wantW, wantH int }{
		{1100, 720, 96, 1100, 720},
		{1920, 1080, 96, 1920, 1080},
		{1400, 720, 96, 1400, 720},
		{550, 600, 96, 1100, 1200},
		{1920, 1080, 144, 1280, 720},
		{1100, 720, 144, 1100, 720},
	} {
		v := fit(tt.width, tt.height, tt.dpi)
		if v.logicalW != tt.wantW || v.logicalH != tt.wantH {
			t.Errorf("%+v => %+v", tt, v)
		}
		for _, point := range [][2]int{{0, 0}, {tt.width / 2, tt.height / 2}, {tt.width - 1, tt.height - 1}} {
			x, y, ok := v.logical(point[0], point[1])
			if !ok || x != point[0]*tt.wantW/tt.width || y != point[1]*tt.wantH/tt.height {
				t.Errorf("mouse at %v in %+v mapped to %d,%d, inside=%v", point, v, x, y, ok)
			}
		}
		if _, _, ok := v.logical(tt.width, 0); ok {
			t.Error("click outside client accepted")
		}
	}
	if _, _, ok := fit(0, 0, 96).logical(0, 0); ok {
		t.Error("minimized click accepted")
	}
}
