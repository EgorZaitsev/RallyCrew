package winui

import (
	"fmt"
	"unsafe"
)

const (
	exTopmost     = 0x8
	exTransparent = 0x20
	exToolWindow  = 0x80
	exLayered     = 0x80000
	exNoActivate  = 0x08000000
	exStyleIndex  = ^uintptr(19) // GWL_EXSTYLE (-20)
)

var (
	getExStyle      = user.NewProc("GetWindowLongPtrW")
	setExStyle      = user.NewProc("SetWindowLongPtrW")
	setWindowPos    = user.NewProc("SetWindowPos")
	layerAttributes = user.NewProc("SetLayeredWindowAttributes")
)

// Overlay is an independent non-activating top-level window on the same
// message thread as the main window. An owned popup would disappear whenever
// the player minimized RallyCrew to watch Discord or return to the game.
type Overlay struct {
	hwnd          uintptr
	main          *Window
	canvas        *Canvas
	width, height int
	draw          func(*Canvas)
	pinned        bool
	interval      uintptr
}

func (w *Window) OpenOverlay(width, height int, draw func(*Canvas)) (*Overlay, error) {
	if w.overlay.Open() {
		return w.overlay, nil
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("некорректный размер оверлея")
	}
	var info struct {
		size          uint32
		monitor, work rect
		flags         uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	monitor, _, _ := user.NewProc("MonitorFromWindow").Call(w.hwnd, 2)
	ok, _, err := user.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return nil, fmt.Errorf("GetMonitorInfoW: %w", err)
	}
	availableW, availableH := int(info.work.right-info.work.left), int(info.work.bottom-info.work.top)
	displayW := max(1, min(900, availableW-32, (availableH-32)*width/height))
	displayH := max(1, displayW*height/width)
	x, y := int(info.work.left)+(availableW-displayW)/2, int(info.work.top)+12
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	hwnd, _, err := createWindow.Call(exTopmost|exToolWindow|exLayered|exNoActivate,
		uintptr(unsafe.Pointer(utf(className))), uintptr(unsafe.Pointer(utf("RallyCrew · Стенограмма поверх окон"))),
		0x80000000, uintptr(x), uintptr(y), uintptr(displayW), uintptr(displayH), 0, 0, instance, 0)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW: %w", err)
	}
	o := &Overlay{hwnd: hwnd, main: w, width: width, height: height, draw: draw, interval: 150}
	w.overlay = o
	windows.Store(hwnd, handler(o.handle))
	if err := o.SetOpacity(85); err != nil {
		o.Close()
		return nil, err
	}
	timer, _, err := user.NewProc("SetTimer").Call(hwnd, 1, 150, 0)
	if timer == 0 {
		o.Close()
		return nil, fmt.Errorf("SetTimer: %w", err)
	}
	showWindow.Call(hwnd, 4) // SW_SHOWNOACTIVATE
	return o, nil
}
func (o *Overlay) Open() bool { return o != nil && o.hwnd != 0 }
func (o *Overlay) Close() {
	if o.Open() {
		destroyWindow.Call(o.hwnd)
	}
}
func (o *Overlay) SetOpacity(percent int) error {
	if !o.Open() || percent < 1 || percent > 100 {
		return fmt.Errorf("некорректная непрозрачность окна")
	}
	alpha := (percent*255 + 50) / 100
	if r, _, err := layerAttributes.Call(o.hwnd, 0, uintptr(alpha), 2); r == 0 {
		return fmt.Errorf("SetLayeredWindowAttributes: %w", err)
	}
	return nil
}
func (o *Overlay) SetPinned(pin bool) error {
	if !o.Open() {
		return fmt.Errorf("оверлей закрыт")
	}
	style, _, err := getExStyle.Call(o.hwnd, exStyleIndex)
	if style == 0 {
		return fmt.Errorf("GetWindowLongPtrW: %w", err)
	}
	next := style &^ exTransparent
	if pin {
		next |= exTransparent
	}
	if r, _, err := setExStyle.Call(o.hwnd, exStyleIndex, next); r == 0 {
		return fmt.Errorf("SetWindowLongPtrW: %w", err)
	}
	const refresh = 0x20 | 0x10 | 0x4 | 0x2 | 0x1 // FRAMECHANGED, NOACTIVATE, NOZORDER, NOMOVE, NOSIZE
	if r, _, err := setWindowPos.Call(o.hwnd, 0, 0, 0, 0, 0, refresh); r == 0 {
		setExStyle.Call(o.hwnd, exStyleIndex, style)
		return fmt.Errorf("SetWindowPos: %w", err)
	}
	o.pinned = pin
	return nil
}
func (o *Overlay) handle(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	switch message {
	case 0x84: // WM_NCHITTEST
		if o.pinned {
			return ^uintptr(0)
		} // HTTRANSPARENT, in addition to layered WS_EX_TRANSPARENT
		return 2 // HTCAPTION uses the native move loop on the whole panel.
	case 0x21: // WM_MOUSEACTIVATE
		return 3 // MA_NOACTIVATE
	case 0x14:
		return 1
	case 0x113:
		invalidate.Call(hwnd, 0, 0)
	case 0x0f:
		o.paint()
	case 0x02:
		windows.Delete(hwnd)
		o.hwnd = 0
		o.main.overlay = nil
		if o.canvas != nil {
			o.canvas.close()
			o.canvas = nil
		}
	default:
		return defaultProc(hwnd, message, wp, lp)
	}
	return 0
}
func (o *Overlay) paint() {
	var ps paintStruct
	dc, _, _ := beginPaint.Call(o.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer endPaint.Call(o.hwnd, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	if o.canvas == nil {
		var err error
		o.canvas, err = sizedCanvas(dc, o.width, o.height)
		if err != nil {
			postMessage.Call(o.hwnd, wmClose, 0, 0)
			return
		}
	}
	o.canvas.animated = false
	o.draw(o.canvas)
	updateFrameInterval(o.hwnd, &o.interval, o.canvas.animated)
	var r rect
	getClientRect.Call(o.hwnd, uintptr(unsafe.Pointer(&r)))
	setStretchMode.Call(dc, 4)
	stretchBlt.Call(dc, 0, 0, uintptr(r.right), uintptr(r.bottom), o.canvas.dc, 0, 0, uintptr(o.width), uintptr(o.height), 0x00cc0020)
}
