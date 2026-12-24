package prompt

import (
	"bufio"
	"strings"
	"testing"
)

func TestFallbackSelect(t *testing.T) {
	options := []Option{{Label: "A"}, {Label: "B"}, {Label: "C", ShowAvailability: true}}
	in := bufio.NewReader(strings.NewReader("2\n\n9\nx\n3\n1"))
	for i, want := range []int{1, 0, -1, -1, -1, 0, 0} { // the last one is EOF
		got, err := fallbackSelect(in, "?", options, 0)
		if want < 0 {
			if err == nil {
				t.Errorf("answer %d: accepted as %d", i, got)
			}
		} else if err != nil || got != want {
			t.Errorf("answer %d: got %d %v, want %d", i, got, err, want)
		}
	}
}

func TestMenuHeightIsFixed(t *testing.T) {
	options := []Option{{Label: "A"}, {Label: "B", ShowAvailability: true, Warning: "taken"}}
	for i := range options {
		if n := strings.Count(renderMenu("?", options, i), "\n"); n != len(options)+2 {
			t.Errorf("option %d: %d lines, want %d", i, n, len(options)+2)
		}
	}
}
