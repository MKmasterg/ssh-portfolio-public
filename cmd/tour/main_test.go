package main

import (
	"strings"
	"testing"
)

func TestHighlight(t *testing.T) {
	text := "Software engineer at Divar; Python and Django at Amirkabir University of Technology."
	colored := (tour{color: true}).highlight(text)
	for _, want := range []string{"\x1b[1;33mSoftware engineer\x1b[0m", "\x1b[1;35mDivar\x1b[0m", "\x1b[1;36mPython\x1b[0m", "\x1b[1;36mDjango\x1b[0m", "\x1b[1;35mAmirkabir University of Technology\x1b[0m"} {
		if !strings.Contains(colored, want) {
			t.Errorf("missing %q in %q", want, colored)
		}
	}
	if got := (tour{}).highlight(text); got != text {
		t.Fatalf("plain output = %q", got)
	}
	if got := (tour{color: true}).highlight("Golang and Cybersecurity"); got != "Golang and Cybersecurity" {
		t.Fatalf("partial word highlighted: %q", got)
	}
}
