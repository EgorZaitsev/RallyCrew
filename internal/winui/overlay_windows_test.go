package winui

import (
	"context"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestNativeOverlay(t *testing.T) {
	if os.Getenv("RALLYCREW_TEST_WINDOW") != "1" {
		t.Skip("requires an interactive desktop")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var w *Window
	var ov *Overlay
	var tested bool
	frames := 0
	err := Run(ctx, "RallyCrew overlay smoke", nil, nil, nil, func(window *Window) {
		w = window
		var err error
		ov, err = w.OpenOverlay(1100, 325, func(c *Canvas) {
			frames++
			c.Fill(0, 0, 1100, 325, 0x29302a)
			c.Clip(20, 20, 10, 10, func() { c.Fill(0, 0, 1100, 325, 0xfefefe) })
			if frames < 5 {
				c.Animate()
				return
			}
			if frames == 5 {
				if ov.interval != 20 {
					t.Errorf("animation timer %d ms", ov.interval)
				}
				inside, _, _ := gdi.NewProc("GetPixel").Call(c.dc, 25, 25)
				outside, _, _ := gdi.NewProc("GetPixel").Call(c.dc, 19, 25)
				if inside != colorRef(0xfefefe) || outside != colorRef(0x29302a) {
					t.Errorf("clipped pixels %#x / %#x", inside, outside)
				}
				return
			}
			if frames != 6 {
				return
			}
			if ov.interval != 150 {
				t.Errorf("idle timer %d ms", ov.interval)
			}
			style, _, _ := getExStyle.Call(ov.hwnd, exStyleIndex)
			if style&(exLayered|exNoActivate|exTopmost) != exLayered|exNoActivate|exTopmost {
				t.Errorf("style = %#x", style)
			}
			hit, _, _ := sendMessage.Call(ov.hwnd, 0x84, 0, 0)
			if hit != 2 {
				t.Errorf("drag hit = %v", hit)
			}
			if err := ov.SetPinned(true); err != nil {
				t.Error(err)
			}
			if err := ov.SetOpacity(65); err != nil {
				t.Error(err)
			}
			var alpha byte
			var flags uint32
			got, _, _ := user.NewProc("GetLayeredWindowAttributes").Call(ov.hwnd, 0, uintptr(unsafe.Pointer(&alpha)), uintptr(unsafe.Pointer(&flags)))
			style, _, _ = getExStyle.Call(ov.hwnd, exStyleIndex)
			hit, _, _ = sendMessage.Call(ov.hwnd, 0x84, 0, 0)
			if got == 0 || alpha != 166 || flags != 2 || style&exTransparent == 0 || int32(hit) != -1 {
				t.Errorf("opacity=%d flags=%v ex=%#x hit=%v", alpha, flags, style, hit)
			}
			if err := ov.SetPinned(false); err != nil {
				t.Error(err)
			}
			style, _, _ = getExStyle.Call(ov.hwnd, exStyleIndex)
			if style&exTransparent != 0 {
				t.Errorf("did not unlock")
			}
			tested = true
			cancel()
		})
		if err != nil {
			t.Error(err)
			cancel()
			return
		}
		postMessage.Call(w.hwnd, 0x112, 0xf020, 0) // SC_MINIMIZE
	})
	if err != nil || !tested || frames < 3 || ov == nil || ov.Open() {
		t.Errorf("run=%v frames=%d tested=%v closed=%v", err, frames, tested, ov != nil && !ov.Open())
	}
}
