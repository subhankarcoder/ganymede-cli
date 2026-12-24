package colorutil

import "testing"

func TestFormat(t *testing.T) {
	for _, c := range []struct {
		rgb  RGB
		mode string
		want string
	}{
		{RGB{99, 102, 241}, "hex", "#6366F1"},
		{RGB{99, 102, 241}, "RGB", "rgb(99, 102, 241)"},
		{RGB{99, 102, 241}, "cmyk", "cmyk(59%, 58%, 0%, 5%)"},
		{RGB{0, 0, 0}, "cmyk", "cmyk(0%, 0%, 0%, 100%)"},
		{RGB{255, 255, 255}, "cmyk", "cmyk(0%, 0%, 0%, 0%)"},
		{RGB{1, 2, 3}, "unknown", "#010203"},
	} {
		if got := c.rgb.Format(c.mode); got != c.want {
			t.Errorf("%v as %s: %s, want %s", c.rgb, c.mode, got, c.want)
		}
	}
}
