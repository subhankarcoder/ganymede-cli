package picker

import (
	"syscall"
	"unsafe"
)

type POINT struct {
	X, Y int32
}

type RECT struct {
	Left, Top, Right, Bottom int32
}

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type MSLLHOOKSTRUCT struct {
	Pt          POINT
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type KBDLLHOOKSTRUCT struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type WNDCLASSEX struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type BLENDFUNCTION struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type ICONINFO struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

const (
	WS_POPUP          = 0x80000000
	WS_EX_TOPMOST     = 0x00000008
	WS_EX_TOOLWINDOW  = 0x00000080
	WS_EX_LAYERED     = 0x00080000
	WS_EX_TRANSPARENT = 0x00000020
	WS_EX_NOACTIVATE  = 0x08000000

	ULW_ALPHA    = 0x00000002
	AC_SRC_ALPHA = 1

	WH_MOUSE_LL    = 14
	WH_KEYBOARD_LL = 13

	WM_DESTROY     = 0x0002
	WM_KEYDOWN     = 0x0100
	WM_KEYUP       = 0x0101
	WM_SYSKEYDOWN  = 0x0104
	WM_MOUSEMOVE   = 0x0200
	WM_LBUTTONDOWN = 0x0201
	WM_LBUTTONUP   = 0x0202
	WM_RBUTTONDOWN = 0x0204
	WM_RBUTTONUP   = 0x0205
	WM_USER        = 0x0400
	WM_USER_EXIT   = WM_USER + 1
	WM_USER_UPDATE = WM_USER + 2

	VK_RETURN = 0x0D
	VK_ESCAPE = 0x1B
	VK_SPACE  = 0x20

	SWP_NOSIZE     = 0x0001
	SWP_NOMOVE     = 0x0002
	SWP_NOACTIVATE = 0x0010
	SWP_SHOWWINDOW = 0x0040
	HWND_TOPMOST   = ^uintptr(0)

	SRCCOPY             = 0x00CC0020
	TRANSPARENT         = 1
	DT_VCENTER          = 0x00000004
	DT_SINGLELINE       = 0x00000020
	FW_NORMAL           = 400
	ANTIALIASED_QUALITY = 4
	DEFAULT_CHARSET     = 1

	GMEM_MOVEABLE  = 0x0002
	CF_UNICODETEXT = 13

	OCR_NORMAL     = 32512
	OCR_IBEAM      = 32513
	OCR_CROSS      = 32515
	OCR_SIZEALL    = 32646
	OCR_HAND       = 32649
	SPI_SETCURSORS = 0x0057

	MONITOR_DEFAULTTONEAREST = 2
	MB_ICONHAND              = 0x00000010
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shcore   = syscall.NewLazyDLL("shcore.dll")

	setProcessDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	setProcessDPIAware        = user32.NewProc("SetProcessDPIAware")
	registerClassExW          = user32.NewProc("RegisterClassExW")
	createWindowExW           = user32.NewProc("CreateWindowExW")
	defWindowProcW            = user32.NewProc("DefWindowProcW")
	destroyWindow             = user32.NewProc("DestroyWindow")
	setWindowPos              = user32.NewProc("SetWindowPos")
	updateLayeredWindow       = user32.NewProc("UpdateLayeredWindow")
	setWindowsHookExW         = user32.NewProc("SetWindowsHookExW")
	unhookWindowsHookEx       = user32.NewProc("UnhookWindowsHookEx")
	callNextHookEx            = user32.NewProc("CallNextHookEx")
	getMessageW               = user32.NewProc("GetMessageW")
	translateMessage          = user32.NewProc("TranslateMessage")
	dispatchMessageW          = user32.NewProc("DispatchMessageW")
	postMessageW              = user32.NewProc("PostMessageW")
	getDC                     = user32.NewProc("GetDC")
	releaseDC                 = user32.NewProc("ReleaseDC")
	createIconIndirect        = user32.NewProc("CreateIconIndirect")
	destroyIcon               = user32.NewProc("DestroyIcon")
	setSystemCursor           = user32.NewProc("SetSystemCursor")
	systemParamsInfo          = user32.NewProc("SystemParametersInfoW")
	copyIcon                  = user32.NewProc("CopyIcon")
	drawTextW                 = user32.NewProc("DrawTextW")
	getCursorPos              = user32.NewProc("GetCursorPos")
	monitorFromPoint          = user32.NewProc("MonitorFromPoint")
	getMonitorInfoW           = user32.NewProc("GetMonitorInfoW")
	messageBeep               = user32.NewProc("MessageBeep")
	openClipboard             = user32.NewProc("OpenClipboard")
	closeClipboard            = user32.NewProc("CloseClipboard")
	emptyClipboard            = user32.NewProc("EmptyClipboard")
	setClipboardData          = user32.NewProc("SetClipboardData")

	createCompatibleDC    = gdi32.NewProc("CreateCompatibleDC")
	createDIBSection      = gdi32.NewProc("CreateDIBSection")
	selectObject          = gdi32.NewProc("SelectObject")
	bitBlt                = gdi32.NewProc("BitBlt")
	deleteDC              = gdi32.NewProc("DeleteDC")
	deleteObject          = gdi32.NewProc("DeleteObject")
	createFontW           = gdi32.NewProc("CreateFontW")
	createBitmap          = gdi32.NewProc("CreateBitmap")
	setTextColor          = gdi32.NewProc("SetTextColor")
	setBkMode             = gdi32.NewProc("SetBkMode")
	getTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
	gdiFlush              = gdi32.NewProc("GdiFlush")

	globalAlloc   = kernel32.NewProc("GlobalAlloc")
	globalFree    = kernel32.NewProc("GlobalFree")
	globalLock    = kernel32.NewProc("GlobalLock")
	globalUnlock  = kernel32.NewProc("GlobalUnlock")
	rtlMoveMemory = kernel32.NewProc("RtlMoveMemory")

	getDpiForMonitor = shcore.NewProc("GetDpiForMonitor")
)

// createDIB creates a top-down 32-bit bitmap and exposes its pixels.
func createDIB(dc uintptr, w, h int32) (uintptr, []uint32) {
	bih := BITMAPINFOHEADER{BiWidth: w, BiHeight: -h, BiPlanes: 1, BiBitCount: 32}
	bih.BiSize = uint32(unsafe.Sizeof(bih))
	var bits unsafe.Pointer
	bmp, _, _ := createDIBSection.Call(dc, uintptr(unsafe.Pointer(&bih)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return 0, nil
	}
	return bmp, unsafe.Slice((*uint32)(bits), int(w)*int(h))
}

// monitorAt returns the bounds and DPI of the monitor nearest to a point.
func monitorAt(x, y int32) (RECT, int32) {
	// POINT is passed by value, packed into one 64-bit register.
	h, _, _ := monitorFromPoint.Call(uintptr(uint32(x))|uintptr(uint32(y))<<32, MONITOR_DEFAULTTONEAREST)
	var mi MONITORINFO
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	getMonitorInfoW.Call(h, uintptr(unsafe.Pointer(&mi)))

	dpi := int32(96)
	if getDpiForMonitor.Find() == nil {
		var dx, dy uint32
		if hr, _, _ := getDpiForMonitor.Call(h, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr == 0 && dx >= 96 {
			dpi = int32(dx)
		}
	}
	return mi.RcMonitor, dpi
}
