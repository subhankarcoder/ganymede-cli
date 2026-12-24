package daemon

import (
	"errors"
	"testing"
	"time"
)

func TestControl(t *testing.T) {
	stopEventName += "Test"
	reloadEventName += "Test"

	if IsRunning() {
		t.Fatal("running before start")
	}
	if was, err := StopRunning(); was || err != nil {
		t.Fatalf("StopRunning without listener: %v %v", was, err)
	}
	c, err := Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(); !errors.Is(err, ErrRunning) {
		t.Errorf("second listener: %v, want ErrRunning", err)
	}
	if !IsRunning() {
		t.Error("not reported as running")
	}

	got := make(chan Command)
	go func() {
		for {
			cmd := c.Wait()
			if cmd == Stop {
				c.Close()
				close(got)
				return
			}
			got <- cmd
		}
	}()
	NotifyReload()
	select {
	case cmd := <-got:
		if cmd != Reload {
			t.Errorf("got %v, want Reload", cmd)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reload not delivered")
	}
	if was, err := StopRunning(); !was || err != nil {
		t.Errorf("StopRunning: %v %v", was, err)
	}
}
