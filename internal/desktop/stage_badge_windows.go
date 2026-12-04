package desktop

import (
	"image"
	"image/color"
	"math"

	"rallycrew/internal/winui"
)

type stageBadge struct {
	width, height         int
	digitSize, unitSize   int
	digitWidth, unitWidth int
}

func stageBadgeFor(value string, meters bool, edge int) stageBadge {
	height := max(18, min(29, edge/5))
	digits := len([]rune(value))
	size := max(11, height-7)
	if digits > 0 {
		size = min(size, max(11, edge*15/(digits*10)))
	}
	b := stageBadge{height: height, digitSize: size, digitWidth: (digits*size*59 + 99) / 100}
	if meters {
		b.unitSize = max(10, size*73/100)
		b.unitWidth = 3 + (b.unitSize*75+99)/100
	}
	b.width = min(edge+16, max(24, b.digitWidth+b.unitWidth+height*2/3))
	return b
}

// Two immutable, oversampled skins serve every badge size, including the
// intermediate frames of an animation, without growing the GDI image cache.
var stageBadgeSkins = [2]*image.RGBA{
	stageBadgeSkin(color.NRGBA{51, 54, 49, 255}, color.NRGBA{78, 82, 74, 255}),
	stageBadgeSkin(color.NRGBA{47, 47, 47, 255}, color.NRGBA{70, 70, 70, 255}),
}

func stageBadgeSkin(fill, stroke color.NRGBA) *image.RGBA {
	return stageRoundedSkin(176, 72, 36, fill, stroke)
}

func stageRoundedSkin(width, height int, radius float64, fill, stroke color.NRGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx := px - min(max(px, radius), float64(width)-radius)
			dy := py - min(max(py, radius), float64(height)-radius)
			inside := radius - math.Hypot(dx, dy)
			if inside <= -0.5 {
				continue
			}
			alpha := min(1.0, inside+0.5)
			border := min(1.0, max(0.0, 2.25-inside))
			blend := func(f, b uint8) uint8 { return uint8(math.Round((1-border)*float64(f) + border*float64(b))) }
			img.Set(x, y, color.NRGBA{blend(fill.R, stroke.R), blend(fill.G, stroke.G), blend(fill.B, stroke.B), uint8(math.Round(255 * alpha))})
		}
	}
	return img
}

func (b stageBadge) draw(p *winui.Canvas, cx, top int, value string, dim bool) {
	left := cx - b.width/2
	skin := stageBadgeSkins[0]
	ink, unitInk := uint32(0xD5D5CA), uint32(0xA6AA9F)
	if dim {
		skin = stageBadgeSkins[1]
		ink, unitInk = 0xBDBDBD, 0x939393
	}
	p.Image(left, top, b.width, b.height, skin)
	x := max(left+3, cx-(b.digitWidth+b.unitWidth)/2)
	y := top + (b.height-b.digitSize)/2
	p.Text(x, y, min(b.width-5, b.digitWidth+3), b.digitSize+4, b.digitSize, stageMono, 600, ink, value)
	if b.unitWidth > 0 {
		p.Text(x+b.digitWidth+3, y+b.digitSize-b.unitSize, b.unitWidth+2, b.unitSize+4, b.unitSize, stageFont, 500, unitInk, "м")
	}
}
