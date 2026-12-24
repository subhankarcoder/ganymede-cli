package hotkey

import (
	"testing"
	"time"
)

func TestParseHotkey(t *testing.T) {
	mods, vk, label, err := ParseHotkey(" Win + ALT+p ")
	if err != nil || mods != MOD_WIN|MOD_ALT || vk != 'P' || label != "Win + Alt + P" {
		t.Errorf("got %#x %#x %q %v", mods, vk, label, err)
	}
	for _, bad := range []string{"", "p", "shift+p", "ctrl", "ctrl+", "ctrl+a+b", "ctrl+é", "ctrl+f99"} {
		if _, _, _, err := ParseHotkey(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestListenStopsAndReleasesHotkey(t *testing.T) {
	const key = "win+ctrl+alt+shift+9"
	mods, vk, _, _ := ParseHotkey(key)
	if !CheckAvailability(mods, vk) {
		t.Skip("test hotkey is taken")
	}
	ready, quit, ended := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() { ended <- Listen(key, func() { close(ready) }, func() {}, quit) }()
	select {
	case <-ready:
	case err := <-ended:
		t.Fatal(err)
	}
	if CheckAvailability(mods, vk) {
		t.Error("hotkey is still free while listening")
	}
	if err := Listen(key, nil, func() {}, nil); err == nil {
		t.Error("the same hotkey was registered twice")
	}
	close(quit)
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("listener did not stop")
	}
	if !CheckAvailability(mods, vk) {
		t.Error("hotkey was not released")
	}
}
