// Package picker implements the full-screen color eyedropper.
package picker

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"ganymede-cli/colorutil"
)

var (
	// ErrCancelled is returned when the user leaves without picking.
	ErrCancelled = errors.New("color picking cancelled by user")
	// ErrBusy is returned when a session is already active in this process.
	ErrBusy = errors.New("eyedropper session already active")
)

// State also read by other threads, through CancelAndWait.
var (
	isBusyPicking atomic.Bool
	hwndLoupe     atomic.Uintptr
)

// sess is the active session. Hooks and the window procedure are called on the
// thread that runs Capture, so it needs no locking.
var sess *session

type session struct {
	active    bool // still accepting input
	succeeded bool
	picked    colorutil.RGB
	curX      int32
	curY      int32

	// The press that ends a session is swallowed together with its release,
	// otherwise the window below sees a stray button-up (a right-button-up
	// opens a context menu).
	awaitButton uintptr
	awaitKey    uint32

	updatePending bool

	screenDC  uintptr
	sampleDC  uintptr
	sampleBmp uintptr
	oldBmp    uintptr
	samples   []uint32
	card      *card
}

type win32Callbacks struct {
	mouse, keyboard, class uintptr
}

var loupeClass, _ = syscall.UTF16PtrFromString("GanymedeLoupeOverlay")

// setupWin32 runs once per process: Windows callbacks can never be freed and
// Go allows only about 2000 of them.
var setupWin32 = sync.OnceValue(func() (cb win32Callbacks) {
	if setProcessDpiAwarenessCtx.Find() == nil {
		setProcessDpiAwarenessCtx.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	} else {
		setProcessDPIAware.Call()
	}

	cb.mouse = syscall.NewCallback(mouseHook)
	cb.keyboard = syscall.NewCallback(keyboardHook)

	wc := WNDCLASSEX{LpfnWndProc: syscall.NewCallback(loupeWndProc), LpszClassName: loupeClass}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	cb.class, _, _ = registerClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	return cb
})

func newSession(mode string) (*session, error) {
	s := &session{active: true}
	var pt POINT
	getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	s.curX, s.curY = pt.X, pt.Y

	s.screenDC, _, _ = getDC.Call(0)
	s.sampleDC, _, _ = createCompatibleDC.Call(s.screenDC)
	s.sampleBmp, s.samples = createDIB(s.screenDC, sampleSize, sampleSize)
	if s.screenDC == 0 || s.sampleDC == 0 || s.sampleBmp == 0 {
		s.close()
		return nil, errors.New("failed to create screen sampler")
	}
	s.oldBmp, _, _ = selectObject.Call(s.sampleDC, s.sampleBmp)

	_, dpi := monitorAt(s.curX, s.curY)
	var err error
	if s.card, err = newCard(mode, dpi); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *session) close() {
	if s.card != nil {
		s.card.close()
	}
	if s.oldBmp != 0 {
		selectObject.Call(s.sampleDC, s.oldBmp)
	}
	if s.sampleBmp != 0 {
		deleteObject.Call(s.sampleBmp)
	}
	if s.sampleDC != 0 {
		deleteDC.Call(s.sampleDC)
	}
	if s.screenDC != 0 {
		releaseDC.Call(0, s.screenDC)
	}
}

// sample captures the desktop pixels around the cursor.
func (s *session) sample() {
	bitBlt.Call(s.sampleDC, 0, 0, sampleSize, sampleSize, s.screenDC,
		uintptr(s.curX-sampleCenter), uintptr(s.curY-sampleCenter), SRCCOPY)
	gdiFlush.Call()
}

// finish records the outcome; the session ends once the press is released.
func (s *session) finish(pick bool) {
	s.active = false
	if pick {
		s.sample()
		s.picked = pixelRGB(s.samples[sampleCenter*sampleSize+sampleCenter])
		s.succeeded = true
	}
}

// onMouse handles a mouse event and reports whether to swallow it.
func (s *session) onMouse(msg uintptr, x, y int32) bool {
	if !s.active {
		if s.awaitButton != 0 && msg == s.awaitButton {
			s.awaitButton = 0
			requestExit()
			return true
		}
		return false
	}
	switch msg {
	case WM_MOUSEMOVE:
		s.curX, s.curY = x, y
		if !s.updatePending {
			s.updatePending = true
			postMessageW.Call(hwndLoupe.Load(), WM_USER_UPDATE, 0, 0)
		}
	case WM_LBUTTONDOWN:
		s.curX, s.curY = x, y
		s.awaitButton = WM_LBUTTONUP
		s.finish(true)
		return true
	case WM_RBUTTONDOWN:
		s.awaitButton = WM_RBUTTONUP
		s.finish(false)
		return true
	}
	return false
}

// onKey handles a key event and reports whether to swallow it.
func (s *session) onKey(msg uintptr, vk uint32) bool {
	down := msg == WM_KEYDOWN || msg == WM_SYSKEYDOWN
	if !s.active {
		if s.awaitKey == 0 || vk != s.awaitKey {
			return false
		}
		if !down {
			s.awaitKey = 0
			requestExit()
		}
		return true // also swallows auto-repeat while the key is held
	}
	if !down {
		return false
	}
	switch vk {
	case VK_ESCAPE, 'Q':
		s.awaitKey = vk
		s.finish(false)
		return true
	case VK_RETURN, VK_SPACE:
		s.awaitKey = vk
		s.finish(true)
		return true
	}
	return false
}

func requestExit() {
	postMessageW.Call(hwndLoupe.Load(), WM_USER_EXIT, 0, 0)
}

func mouseHook(code int32, wParam uintptr, ms *MSLLHOOKSTRUCT) uintptr {
	if code >= 0 && sess != nil && sess.onMouse(wParam, ms.Pt.X, ms.Pt.Y) {
		return 1
	}
	r, _, _ := callNextHookEx.Call(0, uintptr(code), wParam, uintptr(unsafe.Pointer(ms)))
	return r
}

func keyboardHook(code int32, wParam uintptr, kb *KBDLLHOOKSTRUCT) uintptr {
	if code >= 0 && sess != nil && sess.onKey(wParam, kb.VkCode) {
		return 1
	}
	r, _, _ := callNextHookEx.Call(0, uintptr(code), wParam, uintptr(unsafe.Pointer(kb)))
	return r
}

// placeCard puts a w x h card beside the cursor, inside monitor m.
func placeCard(x, y, w, h, gapX, gapY int32, m RECT) (int32, int32) {
	left, top := x+gapX, y+gapY
	if left+w > m.Right {
		left = x - w - gapX
	}
	if top+h > m.Bottom {
		top = y - h - gapY
	}
	return max(left, m.Left), max(top, m.Top)
}

// refresh redraws the card for the current cursor position.
func (s *session) refresh() {
	monitor, dpi := monitorAt(s.curX, s.curY)
	c := s.card
	if c.setDPI(dpi) != nil {
		s.active = false
		requestExit()
		return
	}
	s.sample()
	c.draw(s.samples)

	// Place the visible parts; the shadow may cross the monitor's edge. The
	// gaps keep the card and its shadow out of the sampled pixels.
	edge := c.scale(margin)
	left, top := placeCard(s.curX, s.curY, c.w-2*edge, c.h-2*edge, c.scale(10)-c.overhang, c.scale(20), monitor)
	pos, origin := POINT{left - edge, top - edge}, POINT{}
	size := POINT{c.w, c.h}
	blend := BLENDFUNCTION{SourceConstantAlpha: 255, AlphaFormat: AC_SRC_ALPHA}
	updateLayeredWindow.Call(hwndLoupe.Load(), 0,
		uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)),
		c.dc, uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), ULW_ALPHA)
}

func loupeWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_USER_UPDATE:
		if sess != nil {
			sess.updatePending = false
			if sess.active {
				sess.refresh()
			}
		}
		return 0

	case WM_USER_EXIT:
		destroyWindow.Call(hwnd)
		return 0

	case WM_DESTROY:
		hwndLoupe.Store(0)
		return 0
	}
	r, _, _ := defWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// CancelAndWait ends an active session, so that the system cursors are
// restored before the process exits.
func CancelAndWait(timeout time.Duration) {
	for deadline := time.Now().Add(timeout); isBusyPicking.Load() && time.Now().Before(deadline); {
		if hwndLoupe.Load() != 0 {
			requestExit()
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Capture runs the eyedropper until the user picks a color or cancels.
func Capture(colorMode string) (colorutil.RGB, error) {
	if !isBusyPicking.CompareAndSwap(false, true) {
		return colorutil.RGB{}, ErrBusy
	}
	defer isBusyPicking.Store(false)

	// Windows, hooks and their messages belong to one thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	cb := setupWin32()
	if cb.class == 0 {
		return colorutil.RGB{}, errors.New("failed to register loupe window class")
	}

	s, err := newSession(colorMode)
	if err != nil {
		return colorutil.RGB{}, err
	}
	defer s.close()
	sess = s
	defer func() { sess = nil }()

	hwnd, _, callErr := createWindowExW.Call(
		WS_EX_TOPMOST|WS_EX_TOOLWINDOW|WS_EX_LAYERED|WS_EX_TRANSPARENT|WS_EX_NOACTIVATE,
		uintptr(unsafe.Pointer(loupeClass)), 0, WS_POPUP,
		0, 0, uintptr(s.card.w), uintptr(s.card.h), 0, 0, 0, 0)
	if hwnd == 0 {
		return colorutil.RGB{}, fmt.Errorf("failed to create floating loupe window: %w", callErr)
	}
	hwndLoupe.Store(hwnd)
	defer func() {
		if h := hwndLoupe.Load(); h != 0 {
			destroyWindow.Call(h)
		}
	}()

	// Without both hooks the session could not be ended.
	for _, hook := range [][2]uintptr{{WH_MOUSE_LL, cb.mouse}, {WH_KEYBOARD_LL, cb.keyboard}} {
		h, _, callErr := setWindowsHookExW.Call(hook[0], hook[1], 0, 0)
		if h == 0 {
			return colorutil.RGB{}, fmt.Errorf("failed to install input hook: %w", callErr)
		}
		defer unhookWindowsHookEx.Call(h)
	}

	// Last, so that no earlier failure can leave the cursor changed. A missing
	// custom cursor is only cosmetic.
	defer RestoreCursors()
	_ = setEyedropperCursor()
	s.refresh()
	setWindowPos.Call(hwnd, HWND_TOPMOST, 0, 0, 0, 0, SWP_NOSIZE|SWP_NOMOVE|SWP_NOACTIVATE|SWP_SHOWWINDOW)

	var msg MSG
	for hwndLoupe.Load() != 0 {
		r, _, _ := getMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	if !s.succeeded {
		return colorutil.RGB{}, ErrCancelled
	}
	return s.picked, nil
}

// Pick runs the eyedropper and copies the result to the clipboard. When only
// the copy fails, the picked color is returned together with the error.
func Pick(colorMode string, sound bool) (*colorutil.RGB, string, error) {
	picked, err := Capture(colorMode)
	if err != nil {
		return nil, "", err
	}
	formatted := picked.Format(colorMode)
	if err := SetClipboard(formatted); err != nil {
		messageBeep.Call(MB_ICONHAND)
		return &picked, formatted, err
	}
	if sound {
		messageBeep.Call(0)
	}
	return &picked, formatted, nil
}
