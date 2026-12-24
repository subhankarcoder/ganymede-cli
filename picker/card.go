package picker

import (
	"errors"
	"math"
	"syscall"
	"unsafe"

	"ganymede-cli/colorutil"
)

// The desktop is sampled as a square of sampleSize pixels around the cursor;
// the lens shows the middle gridCells x gridCells of it.
const (
	sampleSize   = 15
	sampleCenter = sampleSize / 2
	gridCells    = 11
)

// Colors are 0x00RRGGBB.
const (
	colWhite = 0xFFFFFF
	colBlack = 0x000000
	colLabel = 0x1E1E1E
)

// Geometry in 96-DPI pixels; scale converts to the monitor's DPI.
const (
	cellSize    = 10
	ringWidth   = 3
	lensSize    = cellSize*gridCells + 2*ringWidth
	labelGap    = 8
	labelHeight = 28
	labelRadius = 6
	labelPad    = 8
	swatchSize  = 14
	margin      = 14 // room for the shadow around the visible parts
	shadowBlur  = 10
	shadowDrop  = 2
)

// surface is a memory bitmap selected into its own device context.
type surface struct {
	dc, bmp, oldBmp uintptr
	pix             []uint32
	w, h            int32
}

func newSurface(w, h int32) (*surface, error) {
	s := &surface{w: w, h: h}
	s.dc, _, _ = createCompatibleDC.Call(0)
	s.bmp, s.pix = createDIB(s.dc, w, h)
	if s.dc == 0 || s.bmp == 0 {
		s.close()
		return nil, errors.New("failed to create preview bitmap")
	}
	s.oldBmp, _, _ = selectObject.Call(s.dc, s.bmp)
	return s, nil
}

func (s *surface) close() {
	if s == nil {
		return
	}
	if s.oldBmp != 0 {
		selectObject.Call(s.dc, s.oldBmp)
	}
	if s.bmp != 0 {
		deleteObject.Call(s.bmp)
	}
	if s.dc != 0 {
		deleteDC.Call(s.dc)
	}
}

// blend paints a color with the given opacity over one pixel. Pixels are
// premultiplied ARGB, as UpdateLayeredWindow expects.
func (s *surface) blend(x, y int32, col uint32, alpha float64) {
	if alpha <= 0 || x < 0 || y < 0 || x >= s.w || y >= s.h {
		return
	}
	p := &s.pix[y*s.w+x]
	*p = over(*p, col, alpha)
}

func over(dst, col uint32, alpha float64) uint32 {
	a := uint32(math.Min(alpha, 1)*255 + 0.5)
	mix := func(shift, src uint32) uint32 {
		return (src*a + (dst>>shift&0xFF)*(255-a) + 127) / 255 << shift
	}
	return mix(24, 255) | mix(16, col>>16&0xFF) | mix(8, col>>8&0xFF) | mix(0, col&0xFF)
}

// shape is a signed distance function: negative inside, in pixels.
type shape func(x, y float64) float64

func circle(cx, cy, r float64) shape {
	return func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) - r }
}

func roundedBox(left, top, w, h, r float64) shape {
	cx, cy := left+w/2, top+h/2
	return func(x, y float64) float64 {
		dx, dy := math.Abs(x-cx)-w/2+r, math.Abs(y-cy)-h/2+r
		return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - r
	}
}

// coverage turns a distance into an anti-aliased opacity.
func coverage(d float64) float64 {
	return math.Max(0, math.Min(1, 0.5-d))
}

func (s *surface) fill(sh shape, col uint32, alpha float64) {
	for y := int32(0); y < s.h; y++ {
		for x := int32(0); x < s.w; x++ {
			s.blend(x, y, col, alpha*coverage(sh(float64(x)+0.5, float64(y)+0.5)))
		}
	}
}

func (s *surface) shadow(sh shape, blur, drop float64) {
	for y := int32(0); y < s.h; y++ {
		for x := int32(0); x < s.w; x++ {
			d := math.Max(sh(float64(x)+0.5, float64(y)+0.5-drop), 0)
			if f := 1 - d/blur; f > 0 {
				s.blend(x, y, colBlack, 0.18*f*f)
			}
		}
	}
}

// card is the floating preview: a round pixel lens above a color label.
type card struct {
	*surface          // what is shown
	base     []uint32 // the parts that never change, drawn once
	label    *surface // scratch bitmap for the label text
	font     uintptr
	mode     string
	dpi      int32
	overhang int32 // how far the label sticks out on each side of the lens
}

func newCard(mode string, dpi int32) (*card, error) {
	c := &card{mode: mode}
	if err := c.setDPI(dpi); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *card) scale(v int32) int32 { return v * c.dpi / 96 }

func (c *card) close() {
	c.surface.close()
	c.label.close()
	if c.font != 0 {
		deleteObject.Call(c.font)
	}
	c.surface, c.label, c.font = nil, nil, 0
}

// setDPI rebuilds the fonts, bitmaps and static parts for a monitor's DPI.
func (c *card) setDPI(dpi int32) error {
	if dpi == c.dpi {
		return nil
	}
	c.close()
	c.dpi = dpi
	s := c.scale
	c.font = createFont(-s(13), FW_NORMAL)

	// Size for the longest value of the mode so the label does not jitter.
	widest := "#DDDDDD"
	switch c.mode {
	case "rgb":
		widest = "rgb(255, 255, 255)"
	case "cmyk":
		widest = "cmyk(100%, 100%, 100%, 100%)"
	}
	textW, err := textWidth(c.font, widest)
	if err != nil {
		return err
	}
	if c.label, err = newSurface(textW, s(labelHeight)); err != nil {
		return err
	}

	labelW := s(labelPad)*3 + s(swatchSize) + textW
	lens := c.lensDiameter()
	c.overhang = max(0, (labelW-lens)/2)
	w := max(lens, labelW) + 2*s(margin)
	h := lens + s(labelGap) + s(labelHeight) + 2*s(margin)
	if c.surface, err = newSurface(w, h); err != nil {
		return err
	}

	blur, drop := float64(s(shadowBlur)), float64(s(shadowDrop))
	cx, cy, r := c.lensCircle()
	x, y := c.labelOrigin()
	box := func(grow float64) shape {
		return roundedBox(float64(x)-grow, float64(y)-grow, float64(labelW)+2*grow, float64(s(labelHeight))+2*grow, float64(s(labelRadius))+grow)
	}
	c.shadow(circle(cx, cy, r), blur, drop)
	c.shadow(box(0), blur, drop)
	c.surface.fill(box(1), colWhite, 0.16) // keeps the label visible on dark screens
	c.surface.fill(box(0), colLabel, 1)
	c.base = append([]uint32(nil), c.pix...)
	return nil
}

func (c *card) lensDiameter() int32 {
	return c.scale(cellSize)*gridCells + 2*c.scale(ringWidth)
}

func (c *card) lensCircle() (cx, cy, r float64) {
	r = float64(c.lensDiameter()) / 2
	left := (c.w - c.lensDiameter()) / 2
	return float64(left) + r, float64(c.scale(margin)) + r, r
}

func (c *card) labelOrigin() (x, y int32) {
	labelW := c.scale(labelPad)*3 + c.scale(swatchSize) + c.label.w
	return (c.w - labelW) / 2, c.scale(margin) + c.lensDiameter() + c.scale(labelGap)
}

// draw renders the preview for a block of sampleSize x sampleSize pixels.
func (c *card) draw(samples []uint32) {
	copy(c.pix, c.base)
	c.drawLens(samples)
	c.drawLabel(samples[sampleCenter*sampleSize+sampleCenter])
}

func (c *card) drawLens(samples []uint32) {
	const offset = (sampleSize - gridCells) / 2
	cx, cy, r := c.lensCircle()
	cell, ring := c.scale(cellSize), float64(c.scale(ringWidth))
	d := c.lensDiameter()
	left, top := (c.w-d)/2, c.scale(margin)
	inner := d - 2*c.scale(ringWidth)

	// The outline of the center pixel: white, edged in black for contrast.
	line := max(1, c.dpi/96)
	c0, c1 := cell*(gridCells/2), cell*(gridCells/2+1)
	inside := func(x, y, grow int32) bool {
		return x >= c0-grow && x < c1+grow && y >= c0-grow && y < c1+grow
	}

	for py := top - 1; py <= top+d; py++ {
		for px := left - 1; px <= left+d; px++ {
			dist := math.Hypot(float64(px)+0.5-cx, float64(py)+0.5-cy)
			c.blend(px, py, colBlack, 0.18*coverage(dist-r-1)) // hairline
			c.blend(px, py, colWhite, coverage(dist-r))        // ring

			x, y := px-left-c.scale(ringWidth), py-top-c.scale(ringWidth)
			if x < 0 || y < 0 || x >= inner || y >= inner {
				continue
			}
			col := samples[(y/cell+offset)*sampleSize+x/cell+offset]
			switch {
			case inside(x, y, 0):
			case inside(x, y, line):
				col = colWhite
			case inside(x, y, 2*line):
				col = colBlack
			case x%cell == 0 || y%cell == 0:
				col = over(0xFF000000|col, colBlack, 0.10) // grid
			}
			c.blend(px, py, col, coverage(dist-(r-ring)))
		}
	}
}

func (c *card) drawLabel(col uint32) {
	x, y := c.labelOrigin()
	pad, size, h := c.scale(labelPad), c.scale(swatchSize), c.scale(labelHeight)

	sx, sy := x+pad, y+(h-size)/2
	radius := float64(c.scale(3))
	rim := roundedBox(float64(sx), float64(sy), float64(size), float64(size), radius)
	core := roundedBox(float64(sx+1), float64(sy+1), float64(size-2), float64(size-2), radius-1)
	for py := sy; py < sy+size; py++ {
		for px := sx; px < sx+size; px++ {
			fx, fy := float64(px)+0.5, float64(py)+0.5
			c.blend(px, py, over(0xFF000000|col, colWhite, 0.25), coverage(rim(fx, fy)))
			c.blend(px, py, col, coverage(core(fx, fy)))
		}
	}

	// GDI cannot draw text with transparency: draw it white on black and use
	// the brightness as opacity.
	t := c.label
	clear(t.pix)
	text, _ := syscall.UTF16FromString(pixelRGB(col).Format(c.mode))
	rect := RECT{Right: t.w, Bottom: t.h}
	old, _, _ := selectObject.Call(t.dc, c.font)
	setBkMode.Call(t.dc, TRANSPARENT)
	setTextColor.Call(t.dc, colWhite)
	drawTextW.Call(t.dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&rect)), DT_VCENTER|DT_SINGLELINE)
	selectObject.Call(t.dc, old)
	gdiFlush.Call()

	tx := sx + size + pad
	for i, p := range t.pix {
		c.blend(tx+int32(i)%t.w, y+int32(i)/t.w, colWhite, float64(p&0xFF)/255)
	}
}

func createFont(height, weight int32) uintptr {
	// Segoe UI ships with both Windows 10 and 11.
	name, _ := syscall.UTF16PtrFromString("Segoe UI")
	f, _, _ := createFontW.Call(uintptr(height), 0, 0, 0, uintptr(weight), 0, 0, 0,
		DEFAULT_CHARSET, 0, 0, ANTIALIASED_QUALITY, 0, uintptr(unsafe.Pointer(name)))
	return f
}

func textWidth(font uintptr, s string) (int32, error) {
	dc, _, _ := createCompatibleDC.Call(0)
	if dc == 0 {
		return 0, errors.New("failed to measure preview text")
	}
	defer deleteDC.Call(dc)
	old, _, _ := selectObject.Call(dc, font)
	defer selectObject.Call(dc, old)

	text, _ := syscall.UTF16FromString(s)
	var size struct{ CX, CY int32 }
	r, _, _ := getTextExtentPoint32W.Call(dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&size)))
	if r == 0 || size.CX <= 0 {
		return 0, errors.New("failed to measure preview text")
	}
	return size.CX, nil
}

func pixelRGB(p uint32) colorutil.RGB {
	return colorutil.RGB{R: uint8(p >> 16), G: uint8(p >> 8), B: uint8(p)}
}
