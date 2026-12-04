// Package winui hosts the native RallyCrew window. UI callbacks and Window
// methods run on the message-loop thread.
package winui

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user                    = syscall.NewLazyDLL("user32.dll")
	gdi                     = syscall.NewLazyDLL("gdi32.dll")
	kernel                  = syscall.NewLazyDLL("kernel32.dll")
	createWindow            = user.NewProc("CreateWindowExW")
	defWindowProc           = user.NewProc("DefWindowProcW")
	getMessage              = user.NewProc("GetMessageW")
	translateMessage        = user.NewProc("TranslateMessage")
	dispatchMessage         = user.NewProc("DispatchMessageW")
	postMessage             = user.NewProc("PostMessageW")
	destroyWindow           = user.NewProc("DestroyWindow")
	showWindow              = user.NewProc("ShowWindow")
	invalidate              = user.NewProc("InvalidateRect")
	getClientRect           = user.NewProc("GetClientRect")
	beginPaint              = user.NewProc("BeginPaint")
	endPaint                = user.NewProc("EndPaint")
	postQuit                = user.NewProc("PostQuitMessage")
	selectObject            = gdi.NewProc("SelectObject")
	deleteObject            = gdi.NewProc("DeleteObject")
	createDC                = gdi.NewProc("CreateCompatibleDC")
	deleteDC                = gdi.NewProc("DeleteDC")
	setStretchMode          = gdi.NewProc("SetStretchBltMode")
	stretchBlt              = gdi.NewProc("StretchBlt")
	getSystemDPI            = user.NewProc("GetDpiForSystem")
	getCursorPos            = user.NewProc("GetCursorPos")
	screenToClient          = user.NewProc("ScreenToClient")
	windowFromPoint         = user.NewProc("WindowFromPoint")
	setCursor               = user.NewProc("SetCursor")
	cursorArrow, cursorHand uintptr
	windows                 sync.Map // HWND -> func(HWND, UINT, WPARAM, LPARAM) LRESULT
	register                = sync.OnceValue(registerWindowClass)
)

const (
	viewW      = 1100
	viewH      = 720
	className  = "RallyCrewNativeWindow"
	wmClose    = 0x10
	wmShutdown = 0x8001
)

type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }
type msg struct {
	hwnd           uintptr
	message        uint32
	wparam, lparam uintptr
	time           uint32
	pt             point
	private        uint32
}
type paintStruct struct {
	dc                 uintptr
	erase              int32
	rc                 rect
	restore, incUpdate int32
	reserved           [32]byte
}
type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menuName, name                     *uint16
	smallIcon                          uintptr
}
type trackSizes struct{ reserved, maxSize, maxPosition, minTrack, maxTrack point }
type viewport struct{ w, h, logicalW, logicalH int }

func fit(w, h, dpi int) viewport {
	if w <= 0 || h <= 0 {
		return viewport{}
	}
	scale := min(float64(w)/viewW, float64(h)/viewH, float64(dpi)/96)
	return viewport{w, h, int(math.Round(float64(w) / scale)), int(math.Round(float64(h) / scale))}
}
func (v viewport) logical(x, y int) (int, int, bool) {
	if x < 0 || y < 0 || x >= v.w || y >= v.h {
		return 0, 0, false
	}
	return x * v.logicalW / v.w, y * v.logicalH / v.h, true
}

func utf(s string) *uint16 {
	u, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", "�"))
	return u
}
func registerWindowClass() error {
	user.NewProc("SetProcessDPIAware").Call()
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	cursorArrow, _, _ = user.NewProc("LoadCursorW").Call(0, 32512)
	cursorHand, _, _ = user.NewProc("LoadCursorW").Call(0, 32649)
	loadIcon := user.NewProc("LoadIconW")
	icon, _, _ := loadIcon.Call(instance, 1)
	if icon == 0 {
		icon, _, _ = loadIcon.Call(0, 32512)
	}
	wc := windowClass{instance: instance, cursor: cursorArrow, icon: icon, background: 16, name: utf(className), proc: syscall.NewCallback(route)}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW: %w", err)
	}
	return nil
}

type handler func(uintptr, uint32, uintptr, uintptr) uintptr

func route(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	if obj, ok := windows.Load(hwnd); ok {
		return obj.(handler)(hwnd, message, wp, lp)
	}
	return defaultProc(hwnd, message, wp, lp)
}
func defaultProc(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	r, _, _ := defWindowProc.Call(hwnd, uintptr(message), wp, lp)
	return r
}

type Window struct {
	hwnd      uintptr
	dpi       int
	overlay   *Overlay
	canvas    *Canvas
	draw      func(*Canvas)
	click     func(int, int)
	key       func(int)
	drawError error
	interval  uintptr
}

func Run(ctx context.Context, title string, draw func(*Canvas), click func(int, int), key func(int), ready func(*Window)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := register(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	const style = 0x00cf0000
	dpi := 96
	if getSystemDPI.Find() == nil {
		if d, _, _ := getSystemDPI.Call(); d > 0 {
			dpi = int(d)
		}
	}
	rc := rect{right: int32(viewW * dpi / 96), bottom: int32(viewH * dpi / 96)}
	user.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&rc)), style, 0, 0)
	work := rect{}
	user.NewProc("SystemParametersInfoW").Call(48, 0, uintptr(unsafe.Pointer(&work)), 0)
	width, height := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if work.right > work.left && work.bottom > work.top {
		width = min(width, int(work.right-work.left))
		height = min(height, int(work.bottom-work.top))
	}
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(utf(className))), uintptr(unsafe.Pointer(utf(title))), style, 0x80000000, 0x80000000, uintptr(width), uintptr(height), 0, 0, instance, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %w", err)
	}
	w := &Window{hwnd: hwnd, dpi: dpi, draw: draw, click: click, key: key, interval: 150}
	windows.Store(hwnd, handler(w.handle))
	defer windows.Delete(hwnd)
	timer, _, err := user.NewProc("SetTimer").Call(hwnd, 1, 150, 0)
	if timer == 0 {
		windows.Delete(hwnd)
		destroyWindow.Call(hwnd)
		return fmt.Errorf("SetTimer: %w", err)
	}
	stop := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-ctx.Done():
			postMessage.Call(hwnd, wmShutdown, 0, 0)
		case <-stop:
		}
	}()
	defer func() {
		close(stop)
		<-stopped
		if w.canvas != nil {
			w.canvas.close()
		}
	}()
	if ready != nil {
		ready(w)
	}
	showWindow.Call(hwnd, 1)
	var m msg
	for {
		r, _, e := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			destroyWindow.Call(hwnd)
			return fmt.Errorf("GetMessageW: %w", e)
		}
		if r == 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	return w.drawError
}
func (w *Window) size() (int, int) {
	var rc rect
	getClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&rc)))
	return int(rc.right), int(rc.bottom)
}
func (w *Window) viewport() viewport {
	width, height := w.size()
	return fit(width, height, w.dpi)
}
func (w *Window) handle(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	switch message {
	case 0x24: // WM_GETMINMAXINFO: keep controls usable in a small restored window.
		// For this message Windows owns the MINMAXINFO and keeps its
		// pointer valid until the window procedure returns.
		sizes := *(**trackSizes)(unsafe.Pointer(&lp))
		sizes.minTrack.x = max(sizes.minTrack.x, int32(600*w.dpi/96))
		sizes.minTrack.y = max(sizes.minTrack.y, int32(400*w.dpi/96))
	case 0x02: // WM_DESTROY
		if w.overlay != nil {
			w.overlay.Close()
		}
		postQuit.Call(0)
	case wmShutdown:
		popup, _, _ := user.NewProc("GetLastActivePopup").Call(hwnd)
		if popup != 0 && popup != hwnd {
			postMessage.Call(popup, wmClose, 0, 0)
		}
		postMessage.Call(hwnd, wmClose, 0, 0)
	case 0x05, 0x113, 0x200: // WM_SIZE, WM_TIMER, WM_MOUSEMOVE
		invalidate.Call(hwnd, 0, 0)
	case 0x20: // WM_SETCURSOR
		if uint16(lp) == 1 && w.canvas != nil {
			w.canvas.setCursor()
			return 1
		}
		return defaultProc(hwnd, message, wp, lp)
	case 0x14: // WM_ERASEBKGND
		return 1
	case 0x0f:
		w.paint()
	case 0x202: // WM_LBUTTONUP
		x, y, ok := w.viewport().logical(int(int16(lp)), int(int16(lp>>16)))
		if ok && w.click != nil {
			w.click(x, y)
			invalidate.Call(hwnd, 0, 0)
		}
	case 0x100: // WM_KEYDOWN
		if w.key != nil {
			w.key(int(wp))
			invalidate.Call(hwnd, 0, 0)
		}
	default:
		return defaultProc(hwnd, message, wp, lp)
	}
	return 0
}
func (w *Window) paint() {
	var ps paintStruct
	dc, _, _ := beginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer endPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	v := w.viewport()
	if v.w == 0 || v.h == 0 {
		return
	}
	if w.canvas == nil || w.canvas.width != v.logicalW || w.canvas.height != v.logicalH {
		c, err := sizedCanvas(dc, v.logicalW, v.logicalH)
		if err != nil {
			w.drawError = err
			postMessage.Call(w.hwnd, wmClose, 0, 0)
			return
		}
		if w.canvas != nil {
			w.canvas.close()
		}
		w.canvas = c
	}
	var pt point
	getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	under, _, _ := windowFromPoint.Call(uintptr(uint64(uint32(pt.x)) | uint64(uint32(pt.y))<<32))
	screenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
	c := w.canvas
	c.mouseX, c.mouseY, c.inside = v.logical(int(pt.x), int(pt.y))
	c.inside = c.inside && under == w.hwnd
	c.hot = false
	c.animated = false
	if w.draw != nil {
		w.draw(c)
	}
	updateFrameInterval(w.hwnd, &w.interval, c.animated)
	if under == w.hwnd && pt.x >= 0 && pt.y >= 0 && int(pt.x) < v.w && int(pt.y) < v.h {
		c.setCursor()
	}
	setStretchMode.Call(dc, 4)
	stretchBlt.Call(dc, 0, 0, uintptr(v.w), uintptr(v.h), w.canvas.dc, 0, 0, uintptr(v.logicalW), uintptr(v.logicalH), 0x00cc0020)
}

func updateFrameInterval(hwnd uintptr, current *uintptr, animated bool) {
	next := uintptr(150)
	if animated {
		next = 20
	}
	if next != *current {
		if ok, _, _ := user.NewProc("SetTimer").Call(hwnd, 1, next, 0); ok != 0 {
			*current = next
		}
	}
}
