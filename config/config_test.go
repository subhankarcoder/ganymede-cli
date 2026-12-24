package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndSave(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	if cfg, err := Load(); err != nil || *cfg != *DefaultConfig() {
		t.Errorf("missing file: %v %v", cfg, err)
	}

	want := &Config{ColorMode: "rgb", Hotkey: "ctrl+shift+k", Theme: "aurora"}
	for i := 0; i < 2; i++ { // the second save replaces the file
		if err := Save(want); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := Load(); err != nil || *got != *want {
		t.Errorf("round trip: %v %v", got, err)
	}
	p, _ := GetConfigPath()
	if files, _ := os.ReadDir(filepath.Dir(p)); len(files) != 1 {
		t.Errorf("temporary files left behind: %v", files)
	}

	os.WriteFile(p, []byte("\xef\xbb\xbf{\"color_mode\":\"CMYK\"}"), 0644)
	if got, err := Load(); err != nil || got.ColorMode != "cmyk" || got.Hotkey != "win+alt+p" {
		t.Errorf("file with BOM: %v %v", got, err)
	}

	os.WriteFile(p, []byte("{broken"), 0644)
	if got, err := Load(); err == nil || got == nil || *got != *DefaultConfig() {
		t.Errorf("broken file: %v %v", got, err)
	}
}
