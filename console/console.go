// Package console detects what the standard streams are attached to and
// prepares the terminal for ANSI output.
package console

import (
	"os"
	"syscall"
	"unsafe"
)

const enableVirtualTerminalProcessing = 0x0004

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	getConsoleMode = kernel32.NewProc("GetConsoleMode")
	setConsoleMode = kernel32.NewProc("SetConsoleMode")

	// Interactive is true when both stdin and stdout are a real console, so
	// cursor movement and single-key input work.
	Interactive bool

	// Color is true when ANSI styling should be written to stdout. It is off
	// for redirected output and when NO_COLOR is set; FORCE_COLOR turns it on.
	Color bool
)

func init() {
	_, inOK := mode(syscall.Stdin)
	outMode, outOK := mode(syscall.Stdout)

	ansi := false
	if outOK {
		r, _, _ := setConsoleMode.Call(uintptr(syscall.Stdout), uintptr(outMode|enableVirtualTerminalProcessing))
		ansi = r != 0
	}

	Interactive = inOK && ansi
	Color = ansi && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	if os.Getenv("FORCE_COLOR") != "" {
		Color = true
	}
}

// mode returns the console mode of h; ok is false when h is not a console.
func mode(h syscall.Handle) (m uint32, ok bool) {
	r, _, _ := getConsoleMode.Call(uintptr(h), uintptr(unsafe.Pointer(&m)))
	return m, r != 0
}
