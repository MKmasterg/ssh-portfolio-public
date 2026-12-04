package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
)

func TestReadProjects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.tsv")
	for _, tc := range []struct {
		data  string
		valid bool
	}{
		{"shopping-mall\thttps://github.com/ykazemim/shopping-mall.git\n", true},
		{"../escape\thttps://github.com/a/b.git\n", false},
		{"name\thttps://example.com/a.git\n", false},
		{"same\thttps://github.com/a/b.git\nsame\thttps://github.com/a/c.git\n", false},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := readProjects(path)
		if (err == nil) != tc.valid {
			t.Errorf("readProjects(%q): %v", tc.data, err)
		}
	}
}
func TestRenderMarkdown(t *testing.T) {
	got := renderMarkdown([]byte("# Heading\n\nA **bold** [link](https://example.com).\n\n- first\n\n```go\ncode\n```\n\x1b[31m"))
	for _, want := range []string{"Heading", "bold", "link (https://example.com)", "first", "code"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if strings.ContainsAny(got, "\x1b#*") {
		t.Errorf("unrendered or unsafe output: %q", got)
	}
}

func TestProjectNavigationReturnsToTour(t *testing.T) {
	m := tour{sections: []section{{title: "Projects", file: "projects/README.txt"}}, projects: []project{{name: "example", url: "https://github.com/a/b.git"}}, width: 100, height: 30}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	browser := next.(tour)
	if !browser.inProjects || cmd == nil {
		t.Fatal("opening Projects did not show the project browser")
	}
	next, _ = browser.Update(viewerClosed{})
	if !next.(tour).inProjects {
		t.Fatal("closing Yazi should return to the project browser")
	}
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if next.(tour).inProjects {
		t.Fatal("q should return to the tour")
	}
}

func TestTourFitsShortTerminal(t *testing.T) {
	m := tour{
		sections: []section{{title: "About"}, {title: "Projects"}, {title: "Skills"}, {title: "Contact"}, {title: "Downloads"}},
		projects: []project{{name: "example"}},
		intro:    true,
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 42, Height: 6})
	m = next.(tour)
	m.selected = len(m.sections) - 1
	check := func(body, text string) {
		t.Helper()
		if !strings.Contains(body, text) {
			t.Errorf("missing %q in %q", text, body)
		}
		rows := strings.Split(body, "\n")
		if len(rows) > m.height {
			t.Errorf("view has %d rows for a %d-row terminal", len(rows), m.height)
		}
		for _, row := range rows {
			if runewidth.StringWidth(row) >= m.width {
				t.Errorf("row exceeds terminal width: %q", row)
			}
		}
	}
	check(m.View(), "> Downloads")
	m.inProjects = true
	m.readme = strings.Repeat("readme row\n", 12)
	m.projectStatus = "Mirror unavailable"
	check(m.View(), "Mirror unavailable")
}
