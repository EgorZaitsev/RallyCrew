package winui

import (
	"context"
	"image"
	"image/color"
	"os"
	"testing"
	"time"
	"unsafe"
)

// This smoke test opens a real window. Keep it opt-in on build machines.
func TestNativeWindow(t *testing.T) {
	if os.Getenv("RALLYCREW_TEST_WINDOW") != "1" {
		t.Skip("set RALLYCREW_TEST_WINDOW=1 on a Windows desktop")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var w *Window
	var frames, clicks int
	var timerWorked, inputWorked bool
	sprite := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < 2; i++ {
		for j := 0; j < 2; j++ {
			sprite.SetRGBA(i, j, color.RGBA{R: 0xc2, G: 0x30, B: 0x11, A: 255})
		}
	}
	var resized time.Time
	var wantX, wantY int
	err := Run(ctx, "RallyCrew UI smoke", func(c *Canvas) {
		frames++
		clientW, clientH := c.Size()
		c.Fill(0, 0, clientW, clientH, 0x203044)
		c.Line(10, 10, 20, 20, 1, 0xffffff)
		c.Image(30, 40, 120, 100, sprite)
		c.Text(10, 170, 480, 100, 24, "Segoe UI", 400, 0xffffff, "Демозаезд\nЛевый 4")
		if frames == 1 {
			// A one-pixel red/transparent grating should retain half its
			// coverage when reduced. GDI's nearest-neighbour AlphaBlend
			// instead picks just one stripe, visibly aliasing thin strokes.
			grating := image.NewRGBA(image.Rect(0, 0, 16, 16))
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x += 2 {
					grating.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
				}
			}
			c.Fill(2, 2, 1, 1, 0)
			c.Image(2, 2, 1, 1, grating)
			filtered, _, _ := gdi.NewProc("GetPixel").Call(c.dc, 2, 2)
			if filtered < 115 || filtered > 140 {
				t.Errorf("downscaled stroke coverage = %#x", filtered)
			}
			got, _, _ := gdi.NewProc("GetPixel").Call(c.dc, 50, 60)
			if got != colorRef(0xc23011) {
				t.Errorf("image pixel = %#x", got)
			}
			user.NewProc("SetWindowPos").Call(w.hwnd, 0, 0, 0, 640, 550, 6)
			resized = time.Now()
		}
		if !timerWorked && time.Since(resized) > 180*time.Millisecond {
			timerWorked = true
			v := w.viewport()
			x, y := v.w-2, v.h-2
			wantX, wantY, _ = v.logical(x, y)
			if clientW != v.logicalW || clientH != v.logicalH || clientH <= viewH {
				t.Errorf("resized surface %d×%d, viewport %+v", clientW, clientH, v)
			}
			postMessage.Call(w.hwnd, 0x202, 0, uintptr(x)|uintptr(y)<<16)
		}
	}, func(x, y int) {
		if x != wantX || y != wantY {
			t.Errorf("click = %d,%d", x, y)
		}
		clicks++
		postMessage.Call(w.hwnd, 0x100, 0x46, 0)
	}, func(key int) {
		if key != 0x46 {
			return
		}
		title := "RallyCrew smoke input"
		value := "Штурман 42"
		go func() {
			find := user.NewProc("FindWindowW")
			for ctx.Err() == nil {
				dlg, _, _ := find.Call(uintptr(unsafe.Pointer(utf(className))), uintptr(unsafe.Pointer(utf(title))))
				if dlg != 0 {
					edit, _, _ := user.NewProc("GetDlgItem").Call(dlg, 3)
					if edit != 0 {
						sendMessage.Call(edit, 0x0c, 0, uintptr(unsafe.Pointer(utf(value))))
						postMessage.Call(edit, 0x100, 13, 0)
						return
					}
				}
				time.Sleep(15 * time.Millisecond)
			}
		}()
		text, ok := w.Input(title, "Имя", "")
		inputWorked = ok && text == value
		cancel()
	}, func(window *Window) { w = window })
	if err != nil || frames < 2 || !timerWorked || clicks != 1 || !inputWorked {
		t.Fatalf("run=%v frames=%d timer=%v clicks=%d input=%v", err, frames, timerWorked, clicks, inputWorked)
	}
}
