package picker

import (
	"errors"
	"math"
	"unsafe"
)

// The pipette points down-left; its tip is the cursor's hotspot.
const (
	cursorSize = 32
	tipX       = 3
	tipY       = 28
)

// pipettePixels draws the eyedropper as 32-bit ARGB: solid black with a clear
// glass tube and a white outline, so that it shows on any background.
func pipettePixels() []uint32 {
	// Parts lie along the axis from the tip: u is the distance from the tip,
	// v the distance from the axis.
	part := func(from, to, halfWidth, radius float64) shape {
		return roundedBox(from, -halfWidth, to-from, 2*halfWidth, radius)
	}
	solids := []shape{
		part(0, 5, 1.3, 1.2),     // nozzle
		part(3, 18, 3.1, 2),      // tube
		part(16.5, 20, 6, 1.6),   // collar
		part(18, 30.5, 3.9, 3.8), // bulb
	}
	glass := part(4.6, 16.5, 1.6, 1)

	pix := make([]uint32, cursorSize*cursorSize)
	for i := range pix {
		x, y := float64(i%cursorSize)+0.5-tipX, tipY-float64(i/cursorSize)-0.5
		u, v := (x+y)/math.Sqrt2, (x-y)/math.Sqrt2
		body := math.Inf(1)
		for _, s := range solids {
			body = math.Min(body, s(u, v))
		}
		outline := coverage(body - 1.4)
		ink := coverage(body) * (1 - coverage(glass(u, v)))
		if outline > 0 {
			gray := uint32(255*(1-ink) + 0.5)
			pix[i] = uint32(outline*255+0.5)<<24 | gray<<16 | gray<<8 | gray
		}
	}
	return pix
}

// setEyedropperCursor replaces the common system cursors with the eyedropper.
// RestoreCursors undoes it.
func setEyedropperCursor() error {
	dc, _, _ := getDC.Call(0)
	defer releaseDC.Call(0, dc)

	hbmColor, bits := createDIB(dc, cursorSize, cursorSize)
	if hbmColor == 0 {
		return errors.New("failed to create cursor bitmap")
	}
	defer deleteObject.Call(hbmColor)
	copy(bits, pipettePixels())

	hbmMask, _, _ := createBitmap.Call(cursorSize, cursorSize, 1, 1, 0)
	if hbmMask == 0 {
		return errors.New("failed to create cursor mask")
	}
	defer deleteObject.Call(hbmMask)

	ii := ICONINFO{XHotspot: tipX, YHotspot: tipY, HbmMask: hbmMask, HbmColor: hbmColor}
	hCursor, _, _ := createIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if hCursor == 0 {
		return errors.New("failed to create cursor")
	}
	defer destroyIcon.Call(hCursor)

	// SetSystemCursor takes ownership of the copy it is given.
	for _, id := range []uintptr{OCR_NORMAL, OCR_IBEAM, OCR_HAND, OCR_CROSS, OCR_SIZEALL} {
		if c, _, _ := copyIcon.Call(hCursor); c != 0 {
			setSystemCursor.Call(c, id)
		}
	}
	return nil
}

// RestoreCursors reloads the user's own cursor scheme.
func RestoreCursors() {
	systemParamsInfo.Call(SPI_SETCURSORS, 0, 0, 0)
}
