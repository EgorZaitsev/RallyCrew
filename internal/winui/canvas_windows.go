package winui

import (
	"fmt"
	"image"
	"syscall"
	"unsafe"

	"golang.org/x/image/draw"
)

var (
	getStockObject = gdi.NewProc("GetStockObject")
	setBrushColor  = gdi.NewProc("SetDCBrushColor")
	fillRect       = user.NewProc("FillRect")
	drawText       = user.NewProc("DrawTextW")
	setTextColor   = gdi.NewProc("SetTextColor")
	createFont     = gdi.NewProc("CreateFontW")
	createPen      = gdi.NewProc("CreatePen")
	moveTo         = gdi.NewProc("MoveToEx")
	lineTo         = gdi.NewProc("LineTo")
	alphaBlend     = syscall.NewLazyDLL("msimg32.dll").NewProc("AlphaBlend")
)

type fontKey struct {
	face         string
	size, weight int
}
type imageKey struct {
	source        *image.RGBA
	width, height int
}
type bitmapInfo struct {
	size               uint32
	width, height      int32
	planes, bits       uint16
	compression, bytes uint32
	xppm, yppm         int32
	used, important    uint32
}
type Canvas struct {
	width, height                         int
	animated                              bool
	mouseX, mouseY                        int
	inside, hot                           bool
	dc, bitmap, oldBitmap, imageDC, brush uintptr
	fonts                                 map[fontKey]uintptr
	images                                map[imageKey]uintptr
	imageOrder                            []imageKey
	oldestImage                           int
}

// Animate requests another frame in 20 ms while a transition is playing.
// The host returns to its normal telemetry refresh rate on the next idle frame.
func (c *Canvas) Animate() { c.animated = true }

// Size returns the drawing area's logical dimensions, including space gained
// when the window is maximized or resized to a different aspect ratio.
func (c *Canvas) Size() (int, int) { return c.width, c.height }

var (
	saveDC    = gdi.NewProc("SaveDC")
	restoreDC = gdi.NewProc("RestoreDC")
	clipRect  = gdi.NewProc("IntersectClipRect")
)

func (c *Canvas) Clip(x, y, w, h int, paint func()) {
	if w <= 0 || h <= 0 {
		return
	}
	saved, _, _ := saveDC.Call(c.dc)
	if saved == 0 {
		return
	}
	defer restoreDC.Call(c.dc, saved)
	result, _, _ := clipRect.Call(c.dc, uintptr(x), uintptr(y), uintptr(x+w), uintptr(y+h))
	if result > 1 {
		paint()
	} // NULLREGION=1, ERROR=0
}

// Hot marks an interactive rectangle and reports whether the pointer is over it.
func (c *Canvas) Hot(x, y, w, h int) bool {
	match := c.inside && c.mouseX >= x && c.mouseY >= y && c.mouseX < x+w && c.mouseY < y+h
	if match {
		c.hot = true
	}
	return match
}
func (c *Canvas) setCursor() {
	cursor := cursorArrow
	if c.hot {
		cursor = cursorHand
	}
	setCursor.Call(cursor)
}
func sizedCanvas(screen uintptr, width, height int) (*Canvas, error) {
	c := &Canvas{width: width, height: height, fonts: make(map[fontKey]uintptr), images: make(map[imageKey]uintptr)}
	c.dc, _, _ = createDC.Call(screen)
	c.imageDC, _, _ = createDC.Call(screen)
	c.bitmap, _, _ = gdi.NewProc("CreateCompatibleBitmap").Call(screen, uintptr(width), uintptr(height))
	if c.dc == 0 || c.imageDC == 0 || c.bitmap == 0 {
		c.close()
		return nil, fmt.Errorf("could not allocate GDI drawing surface")
	}
	c.oldBitmap, _, _ = selectObject.Call(c.dc, c.bitmap)
	c.brush, _, _ = getStockObject.Call(18) // DC_BRUSH
	gdi.NewProc("SetBkMode").Call(c.dc, 1)
	return c, nil
}
func (c *Canvas) close() {
	if c.oldBitmap != 0 {
		selectObject.Call(c.dc, c.oldBitmap)
	}
	if c.bitmap != 0 {
		deleteObject.Call(c.bitmap)
	}
	for _, font := range c.fonts {
		deleteObject.Call(font)
	}
	for _, bitmap := range c.images {
		deleteObject.Call(bitmap)
	}
	if c.imageDC != 0 {
		deleteDC.Call(c.imageDC)
	}
	if c.dc != 0 {
		deleteDC.Call(c.dc)
	}
}
func colorRef(rgb uint32) uintptr { return uintptr(rgb>>16&255 | rgb&0xff00 | (rgb&255)<<16) }
func (c *Canvas) Fill(x, y, w, h int, color uint32) {
	rc := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	setBrushColor.Call(c.dc, colorRef(color))
	fillRect.Call(c.dc, uintptr(unsafe.Pointer(&rc)), c.brush)
}
func (c *Canvas) Text(x, y, w, h, size int, face string, weight int, color uint32, value string) {
	if w <= 0 || h <= 0 || value == "" {
		return
	}
	k := fontKey{face, size, weight}
	font := c.fonts[k]
	if font == 0 {
		font, _, _ = createFont.Call(uintptr(-size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf(face))))
		if font != 0 {
			c.fonts[k] = font
		}
	}
	old, _, _ := selectObject.Call(c.dc, font)
	defer selectObject.Call(c.dc, old)
	setTextColor.Call(c.dc, colorRef(color))
	rc := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	const flags = 0x10 | 0x800 // DT_WORDBREAK | DT_NOPREFIX
	drawText.Call(c.dc, uintptr(unsafe.Pointer(utf(value))), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), flags)
}
func (c *Canvas) Line(x1, y1, x2, y2, width int, color uint32) {
	pen, _, _ := createPen.Call(0, uintptr(width), colorRef(color))
	if pen == 0 {
		return
	}
	old, _, _ := selectObject.Call(c.dc, pen)
	moveTo.Call(c.dc, uintptr(x1), uintptr(y1), 0)
	lineTo.Call(c.dc, uintptr(x2), uintptr(y2))
	selectObject.Call(c.dc, old)
	deleteObject.Call(pen)
}

// Scale premultiplied RGBA before uploading: AlphaBlend always uses point
// sampling when it stretches a DIB, even if the DC requests HALFTONE.
func (c *Canvas) Image(x, y, w, h int, img *image.RGBA) {
	if img == nil || w <= 0 || h <= 0 || img.Rect.Empty() {
		return
	}
	key := imageKey{img, w, h}
	bmp := c.images[key]
	if bmp == 0 {
		if w != img.Rect.Dx() || h != img.Rect.Dy() {
			scaled := image.NewRGBA(image.Rect(0, 0, w, h))
			draw.BiLinear.Scale(scaled, scaled.Rect, img, img.Rect, draw.Src, nil)
			img = scaled
		}
		var data unsafe.Pointer
		info := bitmapInfo{width: int32(w), height: int32(-h), planes: 1, bits: 32}
		info.size = uint32(unsafe.Sizeof(info))
		bmp, _, _ = gdi.NewProc("CreateDIBSection").Call(c.dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&data)), 0, 0)
		if bmp == 0 {
			return
		}
		pixels := unsafe.Slice((*byte)(data), w*h*4)
		for row := 0; row < h; row++ {
			src := img.Pix[row*img.Stride : row*img.Stride+w*4]
			dst := pixels[row*w*4 : (row+1)*w*4]
			for i := 0; i < len(dst); i += 4 {
				dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
			}
		}
		// Animated icons have many transient sizes. Bound both the number
		// of GDI handles and the bitmap memory held by each window.
		const maxCachedImages = 128
		if len(c.imageOrder) == maxCachedImages {
			old := c.imageOrder[c.oldestImage]
			deleteObject.Call(c.images[old])
			delete(c.images, old)
			c.imageOrder[c.oldestImage] = key
			c.oldestImage = (c.oldestImage + 1) % maxCachedImages
		} else {
			c.imageOrder = append(c.imageOrder, key)
		}
		c.images[key] = bmp
	}
	old, _, _ := selectObject.Call(c.imageDC, bmp)
	alphaBlend.Call(c.dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), c.imageDC, 0, 0, uintptr(w), uintptr(h), 0x01ff0000)
	selectObject.Call(c.imageDC, old)
}
