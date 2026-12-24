// Package daemon coordinates the single hotkey listener of a login session.
// Other ganymede processes find and control it through named events.
package daemon

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"ganymede-cli/startup"
)

// Event names. They are variables so tests do not disturb a real listener.
var (
	stopEventName   = `Local\GanymedeListenerStop`
	reloadEventName = `Local\GanymedeListenerReload`
)

const (
	eventModifyState   = 0x0002
	errorAlreadyExists = syscall.Errno(183)
	infinite           = 0xFFFFFFFF

	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	createEventW           = kernel32.NewProc("CreateEventW")
	openEventW             = kernel32.NewProc("OpenEventW")
	setEvent               = kernel32.NewProc("SetEvent")
	waitForMultipleObjects = kernel32.NewProc("WaitForMultipleObjects")
)

// ErrRunning is returned by Acquire when another listener is active.
var ErrRunning = errors.New("the Ganymede listener is already running")

// Command is a request sent to the running listener.
type Command int

const (
	Stop Command = iota
	Reload
)

// Control is held by the listener process for as long as it runs.
type Control struct {
	stop, reload syscall.Handle
}

// Acquire claims the listener role for this process.
func Acquire() (*Control, error) {
	stop, existed, err := createEvent(stopEventName, true)
	if err != nil {
		return nil, err
	}
	if existed {
		syscall.CloseHandle(stop)
		return nil, ErrRunning
	}
	reload, _, err := createEvent(reloadEventName, false)
	if err != nil {
		syscall.CloseHandle(stop)
		return nil, err
	}
	return &Control{stop: stop, reload: reload}, nil
}

// Wait blocks until another process, or RequestStop, sends a command.
func (c *Control) Wait() Command {
	handles := [2]syscall.Handle{c.stop, c.reload}
	r, _, _ := waitForMultipleObjects.Call(2, uintptr(unsafe.Pointer(&handles[0])), 0, infinite)
	if r == 1 {
		return Reload
	}
	return Stop
}

// RequestStop makes Wait return Stop.
func (c *Control) RequestStop() {
	setEvent.Call(uintptr(c.stop))
}

// Close gives up the listener role.
func (c *Control) Close() {
	syscall.CloseHandle(c.stop)
	syscall.CloseHandle(c.reload)
}

// IsRunning reports whether a listener is active in this login session.
func IsRunning() bool {
	h := openEvent(stopEventName)
	if h == 0 {
		return false
	}
	syscall.CloseHandle(h)
	return true
}

// NotifyReload tells a running listener to re-read its configuration.
func NotifyReload() {
	signal(reloadEventName)
}

// StopRunning stops the active listener and waits for it to exit. It reports
// whether there was one.
func StopRunning() (bool, error) {
	if !signal(stopEventName) {
		return false, nil
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if !IsRunning() {
			return true, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	return true, errors.New("the listener did not stop in time")
}

// StartBackground launches a detached listener unless one is already running.
func StartBackground() error {
	if IsRunning() {
		return nil
	}
	exe, err := startup.ListenerExe()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "start", "--silent")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | createNewProcessGroup}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not launch the background listener: %w", err)
	}

	// The listener exits right away when it cannot register its hotkey.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case <-exited:
		return errors.New("the background listener exited immediately; run 'ganymede start' to see why")
	case <-time.After(700 * time.Millisecond):
		return nil
	}
}

func createEvent(name string, manualReset bool) (h syscall.Handle, existed bool, err error) {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, false, err
	}
	var manual uintptr
	if manualReset {
		manual = 1
	}
	r, _, callErr := createEventW.Call(0, manual, 0, uintptr(unsafe.Pointer(p)))
	if r == 0 {
		return 0, false, fmt.Errorf("could not create listener event: %w", callErr)
	}
	return syscall.Handle(r), callErr == errorAlreadyExists, nil
}

func openEvent(name string) syscall.Handle {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	r, _, _ := openEventW.Call(eventModifyState, 0, uintptr(unsafe.Pointer(p)))
	return syscall.Handle(r)
}

func signal(name string) bool {
	h := openEvent(name)
	if h == 0 {
		return false
	}
	defer syscall.CloseHandle(h)
	r, _, _ := setEvent.Call(uintptr(h))
	return r != 0
}
