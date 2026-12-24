package hotkey

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// Win32 modifier constants
const (
	MOD_ALT      = 0x0001
	MOD_CONTROL  = 0x0002
	MOD_SHIFT    = 0x0004
	MOD_WIN      = 0x0008
	MOD_NOREPEAT = 0x4000

	WM_HOTKEY = 0x0312
	WM_QUIT   = 0x0012
)

type POINT struct {
	X, Y int32
}

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	regHotKey          = user32.NewProc("RegisterHotKey")
	unregHotKey        = user32.NewProc("UnregisterHotKey")
	peekMessageW       = user32.NewProc("PeekMessageW")
	getMessageW        = user32.NewProc("GetMessageW")
	postThreadMessageW = user32.NewProc("PostThreadMessageW")

	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	getCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")
)

// HotkeyOption holds information and live availability for a hotkey choice
type HotkeyOption struct {
	Key         string // e.g. "win+alt+p"
	Label       string // e.g. "Win + Alt + P"
	Modifiers   uint32
	VK          uint32
	Description string
	Available   bool
}

// PresetOptions returns the 3 curated hotkey pairs
func PresetOptions() []HotkeyOption {
	return []HotkeyOption{
		{
			Key:         "win+alt+p",
			Label:       "Win + Alt + P",
			Modifiers:   MOD_WIN | MOD_ALT,
			VK:          0x50, // 'P'
			Description: "Recommended for designers: P for Palette / Pixel Pick",
		},
		{
			Key:         "ctrl+alt+c",
			Label:       "Ctrl + Alt + C",
			Modifiers:   MOD_CONTROL | MOD_ALT,
			VK:          0x43, // 'C'
			Description: "Classic shortcut: C for Color picker",
		},
		{
			Key:         "alt+shift+x",
			Label:       "Alt + Shift + X",
			Modifiers:   MOD_ALT | MOD_SHIFT,
			VK:          0x58, // 'X'
			Description: "Ergonomic alternative: X for eXtract",
		},
	}
}

// CheckAvailability tests if a hotkey combination can be registered on this system
func CheckAvailability(modifiers uint32, vk uint32) bool {
	// Only the registering thread can unregister a hotkey.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	testID := 9999
	// Try registering hotkey without MOD_NOREPEAT for test
	r, _, _ := regHotKey.Call(0, uintptr(testID), uintptr(modifiers), uintptr(vk))
	if r == 0 {
		return false
	}
	// Unregister immediately
	unregHotKey.Call(0, uintptr(testID))
	return true
}

// ScanPresetOptions scans all preset hotkeys and checks their live system availability
func ScanPresetOptions() []HotkeyOption {
	presets := PresetOptions()
	for i := range presets {
		presets[i].Available = CheckAvailability(presets[i].Modifiers, presets[i].VK)
	}
	return presets
}

// ParseHotkey parses a string like "win+alt+p" into modifiers and virtual key code
func ParseHotkey(keyStr string) (uint32, uint32, string, error) {
	keyStr = strings.ToLower(strings.TrimSpace(keyStr))
	parts := strings.Split(keyStr, "+")

	var mods uint32
	var vk uint32
	var labelParts []string

	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch p {
		case "win", "windows", "super":
			mods |= MOD_WIN
			labelParts = append(labelParts, "Win")
		case "alt":
			mods |= MOD_ALT
			labelParts = append(labelParts, "Alt")
		case "ctrl", "control":
			mods |= MOD_CONTROL
			labelParts = append(labelParts, "Ctrl")
		case "shift":
			mods |= MOD_SHIFT
			labelParts = append(labelParts, "Shift")
		default:
			// Key code
			if vk != 0 {
				return 0, 0, "", fmt.Errorf("more than one main key")
			}
			if len(p) == 1 {
				ch := rune(p[0])
				if ch >= 'a' && ch <= 'z' {
					vk = uint32(ch - 'a' + 'A')
					labelParts = append(labelParts, strings.ToUpper(p))
				} else if ch >= '0' && ch <= '9' {
					vk = uint32(ch)
					labelParts = append(labelParts, p)
				} else {
					return 0, 0, "", fmt.Errorf("unsupported key character '%s'", p)
				}
			} else {
				return 0, 0, "", fmt.Errorf("unknown key token '%s'", p)
			}
		}
	}

	if vk == 0 {
		return 0, 0, "", fmt.Errorf("hotkey string missing primary key letter (e.g. + P)")
	}

	// A bare letter, or Shift + letter, would be taken away from normal typing.
	if mods&^MOD_SHIFT == 0 {
		return 0, 0, "", fmt.Errorf("hotkey needs at least one of Win, Ctrl or Alt")
	}

	return mods, vk, strings.Join(labelParts, " + "), nil
}

// Label returns the display form of a hotkey, e.g. "Win + Alt + P".
func Label(key string) string {
	if _, _, label, err := ParseHotkey(key); err == nil {
		return label
	}
	return key + " (invalid)"
}

// Listen registers a global hotkey and calls onTrigger for every press until
// quit is closed. onReady is called once the hotkey is registered.
func Listen(key string, onReady, onTrigger func(), quit <-chan struct{}) error {
	mods, vk, label, err := ParseHotkey(key)
	if err != nil {
		return fmt.Errorf("invalid hotkey '%s': %w", key, err)
	}

	// Hotkey messages are delivered to the thread that registered the hotkey.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	const hotkeyID = 1
	r, _, _ := regHotKey.Call(0, hotkeyID, uintptr(mods|MOD_NOREPEAT), uintptr(vk))
	if r == 0 {
		return fmt.Errorf("hotkey '%s' is already in use by another program or Windows. Run 'ganymede config hotkey' to pick an available one", label)
	}
	defer unregHotKey.Call(0, hotkeyID)

	// Create this thread's message queue before anything is posted to it.
	var msg MSG
	peekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)

	threadID, _, _ := getCurrentThreadID.Call()
	done := make(chan struct{})
	watcher := make(chan struct{})
	go func() {
		defer close(watcher)
		select {
		case <-quit:
			postThreadMessageW.Call(threadID, WM_QUIT, 0, 0)
		case <-done:
		}
	}()
	defer func() { close(done); <-watcher }()

	if onReady != nil {
		onReady()
	}

	// GetMessage sleeps until something arrives, so an idle listener uses no CPU.
	for {
		r, _, _ := getMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch {
		case int32(r) < 0:
			return fmt.Errorf("hotkey message loop failed")
		case r == 0: // WM_QUIT
			return nil
		case msg.Message == WM_HOTKEY && msg.WParam == hotkeyID:
			// Run concurrently so the message loop is never blocked
			go onTrigger()
		}
	}
}
