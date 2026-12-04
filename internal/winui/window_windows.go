// Package winui hosts the native RallyCrew window. UI callbacks and Window
// methods run on the message-loop thread. Canvas coordinates are 1100 by 720.
package winui

import (
	"context"
	"fmt"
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
	patBlt                  = gdi.NewProc("PatBlt")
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
type viewport struct{ left, top, w, h int }

func fit(w, h int) viewport {
	if w <= 0 || h <= 0 {
		return viewport{}
	}
	width, height := w, w*viewH/viewW
	if height > h {
		width, height = h*viewW/viewH, h
	}
	return viewport{(w - width) / 2, (h - height) / 2, width, height}
}
func (v viewport) logical(x, y int) (int, int, bool) {
	x, y = x-v.left, y-v.top
	if x < 0 || y < 0 || x >= v.w || y >= v.h {
		return 0, 0, false
	}
	return x * viewW / v.w, y * viewH / v.h, true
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
	rc := rect{right: viewW, bottom: viewH}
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
	w := &Window{hwnd: hwnd, draw: draw, click: click, key: key, interval: 150}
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
func (w *Window) handle(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	switch message {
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
		x, y, ok := fit(w.size()).logical(int(int16(lp)), int(int16(lp>>16)))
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
	width, height := w.size()
	v := fit(width, height)
	if v.w == 0 || v.h == 0 {
		return
	}
	if w.canvas == nil {
		c, err := newCanvas(dc)
		if err != nil {
			w.drawError = err
			postMessage.Call(w.hwnd, wmClose, 0, 0)
			return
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
	if under == w.hwnd && pt.x >= 0 && pt.y >= 0 && int(pt.x) < width && int(pt.y) < height {
		c.setCursor()
	}
	const blackness = 0x42
	if v.top > 0 || v.h < height {
		patBlt.Call(dc, 0, 0, uintptr(width), uintptr(v.top), blackness)
		patBlt.Call(dc, 0, uintptr(v.top+v.h), uintptr(width), uintptr(height-v.top-v.h), blackness)
	}
	if v.left > 0 || v.w < width {
		patBlt.Call(dc, 0, 0, uintptr(v.left), uintptr(height), blackness)
		patBlt.Call(dc, uintptr(v.left+v.w), 0, uintptr(width-v.left-v.w), uintptr(height), blackness)
	}
	setStretchMode.Call(dc, 4)
	stretchBlt.Call(dc, uintptr(v.left), uintptr(v.top), uintptr(v.w), uintptr(v.h), w.canvas.dc, 0, 0, viewW, viewH, 0x00cc0020)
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
