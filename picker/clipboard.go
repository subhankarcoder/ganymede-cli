package picker

import (
	"errors"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// SetClipboard copies text into the Windows clipboard.
func SetClipboard(text string) error {
	// The clipboard is owned by the thread that opened it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	chars, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}

	// Clipboard managers and remote desktop often hold the clipboard briefly.
	opened := false
	for i := 0; i < 20 && !opened; i++ {
		if i > 0 {
			time.Sleep(25 * time.Millisecond)
		}
		r, _, _ := openClipboard.Call(0)
		opened = r != 0
	}
	if !opened {
		return errors.New("the clipboard is locked by another program")
	}
	defer closeClipboard.Call()

	size := uintptr(len(chars) * 2)
	hMem, _, _ := globalAlloc.Call(GMEM_MOVEABLE, size)
	if hMem == 0 {
		return errors.New("could not allocate clipboard memory")
	}
	dst, _, _ := globalLock.Call(hMem)
	if dst == 0 {
		globalFree.Call(hMem)
		return errors.New("could not lock clipboard memory")
	}
	rtlMoveMemory.Call(dst, uintptr(unsafe.Pointer(&chars[0])), size)
	globalUnlock.Call(hMem)

	emptyClipboard.Call()
	// On success the system owns hMem.
	if r, _, _ := setClipboardData.Call(CF_UNICODETEXT, hMem); r == 0 {
		globalFree.Call(hMem)
		return errors.New("could not write to the clipboard")
	}
	return nil
}
