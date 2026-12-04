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
	getExStyle             = user.NewProc("GetWindowLongPtrW")
	setExStyle             = user.NewProc("SetWindowLongPtrW")
	setWindowPos           = user.NewProc("SetWindowPos")
	layerAttributes        = user.NewProc("SetLayeredWindowAttributes")
	overlayRect            = user.NewProc("GetWindowRect")
	overlayMonitorFromRect = user.NewProc("MonitorFromRect")
	overlayMonitorInfo     = user.NewProc("GetMonitorInfoW")
	overlayCursor          = user.NewProc("LoadCursorW")
)

// OverlayBounds is saved in physical virtual-desktop coordinates. X and Y
// may be negative for monitors to the left or above the primary monitor.
type OverlayBounds struct {
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
	Width  int32 `json:"width"`
	Height int32 `json:"height"`
}

func (b OverlayBounds) valid() bool {
	// Malformed preferences must not overflow a Win32 RECT.
	const maxCoord = 1 << 26
	return b.Width > 0 && b.Height > 0 && b.Width < maxCoord && b.Height < maxCoord &&
		b.X >= -maxCoord && b.X <= maxCoord && b.Y >= -maxCoord && b.Y <= maxCoord
}

func (b OverlayBounds) rect() rect { return rect{b.X, b.Y, b.X + b.Width, b.Y + b.Height} }
func currentOverlayBounds(hwnd uintptr) (OverlayBounds, bool) {
	var r rect
	ok, _, _ := overlayRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return OverlayBounds{r.left, r.top, r.right - r.left, r.bottom - r.top}, ok != 0
}

func overlayWorkArea(owner uintptr, saved OverlayBounds) (rect, error) {
	var monitor uintptr
	if saved.valid() {
		r := saved.rect()
		monitor, _, _ = overlayMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 2) // nearest monitor
	} else {
		monitor, _, _ = user.NewProc("MonitorFromWindow").Call(owner, 2)
	}
	var info struct {
		size          uint32
		monitor, work rect
		flags         uint32
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := overlayMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return rect{}, fmt.Errorf("GetMonitorInfoW: %w", err)
	}
	return info.work, nil
}

const overlayMinWidth = 480

func overlayPlacement(work rect, saved OverlayBounds, lw, lh int) OverlayBounds {
	aw, ah := int(work.right-work.left), int(work.bottom-work.top)
	maxW := max(1, min(aw, ah*lw/lh))
	width := 640
	if saved.valid() {
		width = int(saved.Width)
	}
	width = min(maxW, max(overlayMinWidth, width))
	height := max(1, (width*lh+lw/2)/lw)
	x, y := int(work.left)+(aw-width)/2, int(work.top)+12
	if saved.valid() {
		x, y = int(saved.X), int(saved.Y)
	}
	x = max(int(work.left), min(x, int(work.right)-width))
	y = max(int(work.top), min(y, int(work.bottom)-height))
	return OverlayBounds{int32(x), int32(y), int32(width), int32(height)}
}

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
	onPlacement   func(OverlayBounds)
	lastPlacement OverlayBounds
}

func (w *Window) OpenOverlay(width, height int, draw func(*Canvas)) (*Overlay, error) {
	return w.OpenOverlayAt(width, height, draw, OverlayBounds{}, nil)
}

func (w *Window) OpenOverlayAt(width, height int, draw func(*Canvas), saved OverlayBounds, onPlacement func(OverlayBounds)) (*Overlay, error) {
	if w.overlay.Open() {
		return w.overlay, nil
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("некорректный размер оверлея")
	}
	work, err := overlayWorkArea(w.hwnd, saved)
	if err != nil {
		return nil, err
	}
	b := overlayPlacement(work, saved, width, height)
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	hwnd, _, err := createWindow.Call(exTopmost|exToolWindow|exLayered|exNoActivate,
		uintptr(unsafe.Pointer(utf(className))), uintptr(unsafe.Pointer(utf("RallyCrew · Стенограмма поверх окон"))),
		0x80040000, uintptr(b.X), uintptr(b.Y), uintptr(b.Width), uintptr(b.Height), 0, 0, instance, 0) // WS_POPUP | WS_THICKFRAME
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW: %w", err)
	}
	o := &Overlay{hwnd: hwnd, main: w, width: width, height: height, draw: draw, interval: 150}
	w.overlay = o
	windows.Store(hwnd, handler(o.handle))
	// Recalculate the client rect after our handler takes over from DefWindowProc.
	setWindowPos.Call(hwnd, 0, 0, 0, 0, 0, 0x37)
	if err := o.SetOpacity(85); err != nil {
		o.Close()
		return nil, err
	}
	timer, _, err := user.NewProc("SetTimer").Call(hwnd, 1, 150, 0)
	if timer == 0 {
		o.Close()
		return nil, fmt.Errorf("SetTimer: %w", err)
	}
	o.onPlacement, o.lastPlacement = onPlacement, saved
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
func (o *Overlay) rememberPlacement() {
	if o.onPlacement == nil {
		return
	}
	if b, ok := currentOverlayBounds(o.hwnd); ok && b.valid() && b != o.lastPlacement {
		o.lastPlacement = b
		o.onPlacement(b)
	}
}

// Windows hit-test values HTLEFT..HTBOTTOMRIGHT and HTCAPTION. Give corners
// a longer grip along each edge while keeping the interior available for drag.
func overlayHit(b OverlayBounds, x, y int32) uintptr {
	const grip = 8
	r := b.rect()
	if x < r.left || x >= r.right || y < r.top || y >= r.bottom {
		return 0
	}
	left, right := x-r.left < grip, r.right-1-x < grip
	top, bottom := y-r.top < grip, r.bottom-1-y < grip
	if (left || right) && (y-r.top < 2*grip || r.bottom-1-y < 2*grip) ||
		(top || bottom) && (x-r.left < 2*grip || r.right-1-x < 2*grip) {
		west, north := x < r.left+b.Width/2, y < r.top+b.Height/2
		switch {
		case west && north:
			return 13
		case north:
			return 14
		case west:
			return 16
		default:
			return 17
		}
	}
	switch {
	case left:
		return 10
	case right:
		return 11
	case top:
		return 12
	case bottom:
		return 15
	default:
		return 2
	}
}

func overlaySized(edge uintptr, prior, proposed rect, lw, lh int) rect {
	w, h := int(proposed.right-proposed.left), int(proposed.bottom-proposed.top)
	dw, dh := w-int(prior.right-prior.left), h-int(prior.bottom-prior.top)
	if dw < 0 {
		dw = -dw
	}
	if dh < 0 {
		dh = -dh
	}
	if edge == 3 || edge == 6 || edge != 1 && edge != 2 && dh*lw > dw*lh {
		w = (h*lw + lh/2) / lh
	}
	w = max(overlayMinWidth, w)
	h = max(1, (w*lh+lw/2)/lw)
	x, y := prior.left, prior.top
	switch edge {
	case 1, 4, 7:
		x = prior.right - int32(w)
	case 3, 6:
		x = prior.left + (prior.right-prior.left-int32(w))/2
	}
	switch edge {
	case 3, 4, 5:
		y = prior.bottom - int32(h)
	case 1, 2:
		y = prior.top + (prior.bottom-prior.top-int32(h))/2
	}
	return rect{x, y, x + int32(w), y + int32(h)}
}

// WM_SIZING passes the address of a native RECT, valid during this callback.
func overlaySizing(lp uintptr) *rect { return *(**rect)(unsafe.Pointer(&lp)) }

func (o *Overlay) handle(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	switch message {
	case 0x83: // WM_NCCALCSIZE: keep all of the thick frame client-drawn.
		return 0
	case 0x84: // WM_NCHITTEST
		if o.pinned {
			return ^uintptr(0)
		} // HTTRANSPARENT, in addition to layered WS_EX_TRANSPARENT
		b, _ := currentOverlayBounds(hwnd)
		return overlayHit(b, int32(int16(lp)), int32(int16(lp>>16)))
	case 0x20: // WM_SETCURSOR
		var id uintptr
		switch uint16(lp) {
		case 2:
			id = 32646 // IDC_SIZEALL
		case 10, 11:
			id = 32644
		case 12, 15:
			id = 32645
		case 13, 17:
			id = 32642
		case 14, 16:
			id = 32643
		default:
			return defaultProc(hwnd, message, wp, lp)
		}
		cursor, _, _ := overlayCursor.Call(0, id)
		setCursor.Call(cursor)
		return 1
	case 0x214: // WM_SIZING
		if !o.pinned && lp != 0 {
			b, ok := currentOverlayBounds(hwnd)
			if ok {
				p := overlaySizing(lp)
				*p = overlaySized(wp, b.rect(), *p, o.width, o.height)
				return 1
			}
		}
	case 0x232: // WM_EXITSIZEMOVE
		o.rememberPlacement()
	case 0x05: // WM_SIZE
		invalidate.Call(hwnd, 0, 0)
	case 0x21: // WM_MOUSEACTIVATE
		return 3 // MA_NOACTIVATE
	case 0x14:
		return 1
	case 0x113:
		invalidate.Call(hwnd, 0, 0)
	case 0x0f:
		o.paint()
	case 0x02:
		o.rememberPlacement()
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
