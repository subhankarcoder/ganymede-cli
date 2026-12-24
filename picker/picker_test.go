package picker

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func samplesOf(col uint32) []uint32 {
	s := make([]uint32, sampleSize*sampleSize)
	for i := range s {
		s[i] = col
	}
	return s
}

func TestCardShowsSampledColor(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144, 192, 288} {
		c, err := newCard("hex", dpi)
		if err != nil {
			t.Fatal(err)
		}
		c.draw(samplesOf(0x00FF5733)) // no two channels alike
		cx, cy, _ := c.lensCircle()
		if got := c.pix[int32(cy)*c.w+int32(cx)]; got != 0xFFFF5733 {
			t.Errorf("%d dpi: lens center is %08X, want FFFF5733", dpi, got)
		}
		x, y := c.labelOrigin()
		x, y = x+c.scale(labelPad+swatchSize/2), y+c.scale(labelHeight/2)
		if got := c.pix[y*c.w+x]; got != 0xFFFF5733 {
			t.Errorf("%d dpi: swatch is %08X, want FFFF5733", dpi, got)
		}
		if c.pix[0] != 0 {
			t.Errorf("%d dpi: corner is %08X, want transparent", dpi, c.pix[0])
		}
		for i, p := range c.pix { // required by UpdateLayeredWindow
			if a := p >> 24; p>>16&0xFF > a || p>>8&0xFF > a || p&0xFF > a {
				t.Fatalf("%d dpi: pixel %d is not premultiplied: %08X", dpi, i, p)
			}
		}
		c.close()
	}
}

func BenchmarkDraw(b *testing.B) {
	c, err := newCard("cmyk", 192)
	if err != nil {
		b.Fatal(err)
	}
	defer c.close()
	samples := samplesOf(0x336699)
	for b.Loop() {
		c.draw(samples)
	}
}

func TestPlaceCardStaysOnMonitor(t *testing.T) {
	// A monitor to the left of, and above, the primary one.
	m := RECT{Left: -1920, Top: -200, Right: 0, Bottom: 880}
	for _, p := range [][2]int32{{-1920, -200}, {-1, -200}, {-1920, 879}, {-1, 879}, {-960, 300}} {
		x, y := placeCard(p[0], p[1], 300, 84, 16, 12, m)
		if x < m.Left || y < m.Top || x+300 > m.Right || y+84 > m.Bottom {
			t.Errorf("cursor %v: card at (%d, %d) leaves the monitor", p, x, y)
		}
		if p[0] >= x-1 && p[0] < x+300 && p[1] >= y-1 && p[1] < y+84 {
			t.Errorf("cursor %v: card at (%d, %d) covers it", p, x, y)
		}
	}
}

func TestPressIsSwallowedUntilReleased(t *testing.T) {
	s := &session{active: true}
	if !s.onMouse(WM_RBUTTONDOWN, 0, 0) || s.active {
		t.Fatal("right click did not cancel")
	}
	if s.onMouse(WM_LBUTTONUP, 0, 0) {
		t.Error("swallowed an unrelated button")
	}
	if !s.onMouse(WM_RBUTTONUP, 0, 0) {
		t.Error("the release reached the window below")
	}

	s = &session{active: true}
	const vkF2 = 0x71 // same value as 'q'
	if s.onKey(WM_KEYDOWN, vkF2) {
		t.Error("F2 cancelled the session")
	}
	if !s.onKey(WM_KEYDOWN, VK_ESCAPE) || !s.onKey(WM_KEYDOWN, VK_ESCAPE) || !s.onKey(WM_KEYUP, VK_ESCAPE) {
		t.Error("Esc, its auto-repeat or its release was not swallowed")
	}
	if s.succeeded {
		t.Error("a cancelled session reported a color")
	}
}

// TestLiveSession shows the real eyedropper for a moment, so it only runs on
// request.
func TestLiveSession(t *testing.T) {
	if os.Getenv("GANYMEDE_DESKTOP_TEST") == "" {
		t.Skip("set GANYMEDE_DESKTOP_TEST=1 to run on this desktop")
	}
	for i := 0; i < 5; i++ {
		done := make(chan error, 1)
		go func() {
			_, err := Capture("rgb")
			done <- err
		}()
		time.Sleep(100 * time.Millisecond)
		if _, err := Capture("hex"); err != ErrBusy {
			t.Errorf("second session: %v, want ErrBusy", err)
		}
		CancelAndWait(2 * time.Second)
		select {
		case err := <-done:
			if err != ErrCancelled {
				t.Fatalf("round %d: %v, want ErrCancelled", i, err)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("round %d: session did not end", i)
		}
	}
}

// TestRenderCards writes the eyedropper on light and dark backgrounds to PNG
// files for visual review.
func TestRenderCards(t *testing.T) {
	dir := os.Getenv("GANYMEDE_CARD_DIR")
	if dir == "" {
		t.Skip("set GANYMEDE_CARD_DIR to write preview images")
	}
	samples := samplesOf(0)
	for i := range samples {
		x, y := uint32(i%sampleSize), uint32(i/sampleSize)
		samples[i] = (250-x*7)<<16 | (90+y*9)<<8 | (60 + x*9)
		if x+y > 17 {
			samples[i] = 0xF4F4F5
		}
	}
	for _, dpi := range []int32{96, 192} {
		img := image.NewRGBA(image.Rect(0, 0, int(840*dpi/96), int(210*dpi/96)))
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				bg := color.RGBA{245, 245, 245, 255}
				if x >= img.Rect.Dx()/2 {
					bg = color.RGBA{24, 24, 27, 255}
				}
				img.SetRGBA(x, y, bg)
			}
		}
		put := func(x, y int, p uint32, premultiplied bool) {
			d := img.RGBAAt(x, y)
			a := p >> 24
			mix := func(src uint32, dst uint8) uint8 {
				if !premultiplied {
					src = src * a / 255
				}
				return uint8(src + uint32(dst)*(255-a)/255)
			}
			img.SetRGBA(x, y, color.RGBA{mix(p>>16&0xFF, d.R), mix(p>>8&0xFF, d.G), mix(p&0xFF, d.B), 255})
		}
		for i, mode := range []string{"hex", "rgb", "hex", "cmyk"} {
			c, err := newCard(mode, dpi)
			if err != nil {
				t.Fatal(err)
			}
			c.draw(samples)
			curX, curY := c.scale(int32(25+210*i)), c.scale(35)
			left := int(curX + c.scale(10-margin) - c.overhang)
			top := int(curY + c.scale(20-margin))
			for j, p := range c.pix {
				put(left+j%int(c.w), top+j/int(c.w), p, true)
			}
			for j, p := range pipettePixels() {
				put(int(curX)-tipX+j%cursorSize, int(curY)-tipY+j/cursorSize, p, false)
			}
			c.close()
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("eyedropper-%d.png", dpi)))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, img)
		f.Close()
	}
}
