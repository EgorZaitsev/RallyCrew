package winui

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestOverlayPlacement(t *testing.T) {
	work := rect{-1600, 40, 0, 940}
	for _, tt := range []struct {
		name        string
		saved, want OverlayBounds
	}{
		{"default on left monitor", OverlayBounds{}, OverlayBounds{-1120, 52, 640, 211}},
		{"restored tall narrow", OverlayBounds{-900, 200, 180, 640}, OverlayBounds{-900, 200, 180, 640}},
		{"disconnected monitor", OverlayBounds{2200, 1300, 700, 231}, OverlayBounds{-700, 709, 700, 231}},
		{"minimum", OverlayBounds{-3000, -1000, 10, 4}, OverlayBounds{-1600, 40, 160, 90}},
		{"oversized width", OverlayBounds{10, 300, 2400, 792}, OverlayBounds{-1600, 148, 1600, 792}},
		{"oversized height", OverlayBounds{-900, 80, 320, 1200}, OverlayBounds{-900, 40, 320, 900}},
		{"corrupt", OverlayBounds{1 << 30, 0, 500, 300}, OverlayBounds{-1120, 52, 640, 211}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := overlayPlacement(work, tt.saved, 640, 211); got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
	if got := overlayPlacement(rect{0, 0, 128, 75}, OverlayBounds{}, 640, 211); got.Width != 128 || got.Height != 75 {
		t.Fatalf("overlay outside small work area: %+v", got)
	}
	if got := overlayPlacement(work, OverlayBounds{}, 220, 360); got.Width != 220 || got.Height != 360 {
		t.Fatalf("initial dimensions in pixels: %+v", got)
	}
}

func TestOverlayHitZones(t *testing.T) {
	b := OverlayBounds{-690, 50, 640, 211}
	for _, tt := range []struct {
		x, y int32
		hit  uintptr
	}{
		{0, 0, 13}, {320, 0, 12}, {639, 0, 14}, {0, 100, 10}, {639, 100, 11},
		{0, 210, 16}, {320, 210, 15}, {639, 210, 17}, {320, 100, 2}, {640, 50, 0},
	} {
		if got := overlayHit(b, b.X+tt.x, b.Y+tt.y); got != tt.hit {
			t.Errorf("(%d,%d) = %d, want %d", tt.x, tt.y, got, tt.hit)
		}
	}
}

// This opt-in check uses the system's actual nonclient move/size loop. Each
// press is guarded by WindowFromPoint to target only the test's own overlay.
func TestNativeOverlayDrag(t *testing.T) {
	if os.Getenv("RALLYCREW_TEST_OVERLAY_DRAG") != "1" {
		t.Skip("requires an interactive desktop and pointer input")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	saved := make(chan OverlayBounds, 8)
	done := make(chan error, 1)
	var last OverlayBounds
	err := Run(ctx, "RallyCrew overlay resize QA", nil, nil, nil, func(w *Window) {
		o, err := w.OpenOverlayAt(640, 211, func(c *Canvas) {
			width, height := c.Size()
			var rc rect
			getClientRect.Call(w.overlay.hwnd, uintptr(unsafe.Pointer(&rc)))
			if int(rc.right) != width || int(rc.bottom) != height {
				t.Errorf("canvas %dx%d vs client %dx%d", width, height, rc.right, rc.bottom)
			}
			c.Fill(0, 0, width, height, 0x263344)
		}, OverlayBounds{}, func(b OverlayBounds) { saved <- b })
		if err != nil {
			done <- err
			cancel()
			return
		}
		hwnd := o.hwnd
		go func() {
			err := exerciseOverlayDrag(t, hwnd, saved, &last)
			done <- err
			cancel()
		}()
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("resized, moved and saved overlay at %+v", last)
	default:
		t.Fatal("native resize timed out")
	}
	reopen, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	err = Run(reopen, "RallyCrew restore QA", nil, nil, nil, func(w *Window) {
		o, err := w.OpenOverlayAt(640, 211, func(c *Canvas) {}, last, nil)
		if err != nil {
			t.Error(err)
		} else if got, _ := currentOverlayBounds(o.hwnd); got != last {
			t.Errorf("reopened at %+v, want %+v", got, last)
		}
		stop()
	})
	if err != nil {
		t.Fatal(err)
	}
}

func exerciseOverlayDrag(t *testing.T, hwnd uintptr, saved <-chan OverlayBounds, last *OverlayBounds) error {
	getPos, setPos := user.NewProc("GetCursorPos"), user.NewProc("SetCursorPos")
	underPointer, mouse := user.NewProc("WindowFromPoint"), user.NewProc("mouse_event")
	var original point
	if ok, _, err := getPos.Call(uintptr(unsafe.Pointer(&original))); ok == 0 {
		return fmt.Errorf("GetCursorPos: %w", err)
	}
	defer setPos.Call(uintptr(original.x), uintptr(original.y))
	time.Sleep(150 * time.Millisecond)
	b, ok := currentOverlayBounds(hwnd)
	if !ok || b.Width != 640 || b.Height != 211 {
		return fmt.Errorf("default bounds: %+v", b)
	}
	var client rect
	getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	if client.right != b.Width || client.bottom != b.Height {
		return fmt.Errorf("client area %+v vs window %+v", client, b)
	}
	for _, step := range []struct {
		hit, cursor uintptr
		dx, dy      int32
	}{
		{11, 32644, -80, 18}, // right edge, ignore vertical mouse movement
		{15, 32645, 24, 52},  // bottom edge, ignore horizontal mouse movement
		{17, 32642, -21, 16}, // corner
		{2, 32646, 24, 32},   // move from the interior
	} {
		x, y := b.X+b.Width/2, b.Y+b.Height/2
		dx, dy := step.dx, step.dy
		want := b
		switch step.hit {
		case 11:
			x = b.X + b.Width - 3
			want.Width += dx
		case 15:
			y = b.Y + b.Height - 3
			want.Height += dy
		case 17:
			x, y = b.X+b.Width-3, b.Y+b.Height-3
			want.Width += dx
			want.Height += dy
		case 2:
			want.X += dx
			want.Y += dy
		}
		setPos.Call(uintptr(x), uintptr(y))
		time.Sleep(80 * time.Millisecond)
		packed := uintptr(uint64(uint32(x)) | uint64(uint32(y))<<32)
		if handle, _, _ := underPointer.Call(packed); handle != hwnd {
			return fmt.Errorf("test point %d,%d is obscured", x, y)
		}
		lp := uintptr(uint32(uint16(x)) | uint32(uint16(y))<<16)
		if hit, _, _ := sendMessage.Call(hwnd, 0x84, 0, lp); hit != step.hit {
			return fmt.Errorf("hit %d, want %d", hit, step.hit)
		}
		var ci struct {
			size, flags uint32
			cursor      uintptr
			position    point
		}
		ci.size = uint32(unsafe.Sizeof(ci))
		wantCursor, _, _ := overlayCursor.Call(0, step.cursor)
		if ok, _, _ := user.NewProc("GetCursorInfo").Call(uintptr(unsafe.Pointer(&ci))); ok == 0 || ci.cursor != wantCursor {
			return fmt.Errorf("hit=%d, cursor %#x, want %#x", step.hit, ci.cursor, wantCursor)
		}
		mouse.Call(2, 0, 0, 0, 0) // LEFTDOWN
		time.Sleep(60 * time.Millisecond)
		for i := int32(1); i <= 5; i++ {
			setPos.Call(uintptr(x+dx*i/5), uintptr(y+dy*i/5))
			time.Sleep(35 * time.Millisecond)
		}
		select {
		case early := <-saved:
			mouse.Call(4, 0, 0, 0, 0)
			return fmt.Errorf("saved before release: %+v", early)
		default:
		}
		mouse.Call(4, 0, 0, 0, 0) // LEFTUP
		var got OverlayBounds
		select {
		case got = <-saved:
		case <-time.After(1500 * time.Millisecond):
			observed, _ := currentOverlayBounds(hwnd)
			return fmt.Errorf("no completed move/resize (hit=%d): old=%+v observed=%+v", step.hit, b, observed)
		}
		if got != want {
			return fmt.Errorf("hit %d: %+v -> %+v, want %+v", step.hit, b, got, want)
		}
		t.Logf("hit %d: %dx%d -> %dx%d", step.hit, b.Width, b.Height, got.Width, got.Height)
		b = got
	}
	*last = b
	return nil
}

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
			b, _ := currentOverlayBounds(ov.hwnd)
			center := uintptr(uint32(uint16(b.X+b.Width/2)) | uint32(uint16(b.Y+b.Height/2))<<16)
			hit, _, _ := sendMessage.Call(ov.hwnd, 0x84, 0, center)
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
			hit, _, _ = sendMessage.Call(ov.hwnd, 0x84, 0, center)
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
