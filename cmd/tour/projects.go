package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type project struct{ name, url string }

var projectName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var projectURL = regexp.MustCompile(`^https://github\.com/[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+\.git$`)

func readProjects(path string) ([]project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var projects []project
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 2 || !projectName.MatchString(fields[0]) || !projectURL.MatchString(fields[1]) || seen[fields[0]] {
			return nil, fmt.Errorf("invalid project list")
		}
		seen[fields[0]] = true
		projects = append(projects, project{fields[0], fields[1]})
	}
	return projects, nil
}

// Render Markdown as readable terminal text without interpreting terminal escapes.
func renderMarkdown(source []byte) string {
	source = bytes.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, source)
	doc := goldmark.DefaultParser().Parse(text.NewReader(source))
	var b strings.Builder
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch v := n.(type) {
		case *ast.Text:
			if entering {
				b.Write(v.Segment.Value(source))
				if v.SoftLineBreak() || v.HardLineBreak() {
					b.WriteByte('\n')
				}
			}
		case *ast.String:
			if entering {
				b.Write(v.Value)
			}
		case *ast.Heading:
			if entering {
				b.WriteString("\n")
			} else {
				b.WriteString("\n\n")
			}
		case *ast.Paragraph:
			if !entering {
				b.WriteString("\n\n")
			}
		case *ast.ListItem:
			if entering {
				b.WriteString("  • ")
			}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			if entering {
				lines := n.Lines()
				for i := 0; i < lines.Len(); i++ {
					b.WriteString("  ")
					segment := lines.At(i)
					b.Write(segment.Value(source))
				}
				b.WriteByte('\n')
			}
		case *ast.Link:
			if !entering {
				b.WriteString(" (" + string(v.Destination) + ")")
			}
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}

type readmeLoaded struct {
	index int
	text  string
}
type cloneFinished struct {
	path string
	err  error
}

func loadReadme(p project, index int) tea.Cmd {
	return func() tea.Msg {
		mirror := filepath.Join("/project-cache", p.name+".git")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		names, err := exec.CommandContext(ctx, "git", "--git-dir", mirror, "ls-tree", "--name-only", "HEAD").Output()
		if err != nil {
			return readmeLoaded{index, "Mirror unavailable. Ask the owner to refresh the project cache."}
		}
		for _, name := range strings.Split(string(names), "\n") {
			if strings.EqualFold(name, "readme.md") || strings.EqualFold(name, "readme.markdown") || strings.EqualFold(name, "readme") || strings.EqualFold(name, "readme.txt") {
				data, err := exec.CommandContext(ctx, "git", "--git-dir", mirror, "show", "HEAD:"+name).Output()
				if err == nil {
					if len(data) > 256*1024 {
						data = data[:256*1024]
					}
					return readmeLoaded{index, renderMarkdown(data)}
				}
			}
		}
		return readmeLoaded{index, "No README found in this project."}
	}
}
func cloneProject(p project) tea.Cmd {
	return func() tea.Msg {
		path := filepath.Join(os.Getenv("HOME"), "projects", p.name)
		if _, err := os.Lstat(path); err == nil {
			return cloneFinished{path, nil}
		} else if !os.IsNotExist(err) {
			return cloneFinished{"", err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "clone", "--", p.url, path).CombinedOutput()
		if err != nil {
			return cloneFinished{"", fmt.Errorf("clone failed: %s", strings.TrimSpace(string(out)))}
		}
		return cloneFinished{path, nil}
	}
}
func openYazi(path string) tea.Cmd {
	return tea.ExecProcess(exec.Command("yazi", path), func(err error) tea.Msg { return viewerClosed{err} })
}

func (m tour) projectSidebar() int {
	if m.width < 65 || m.shortView() {
		return 0
	}
	return 28
}

func (m tour) projectPage() int {
	if m.shortView() {
		return max(1, m.height-4)
	}
	return max(1, m.page()-1)
}

func (m tour) projectLines() []string {
	return wrap(m.readme, max(1, m.width-m.projectSidebar()-1))
}

func (m tour) maxProjectScroll() int {
	return max(0, len(m.projectLines())-m.projectPage())
}

func (m tour) projectView() string {
	var b strings.Builder
	b.WriteString(m.tint("Projects / README", "36") + "\n")
	if !m.shortView() {
		b.WriteByte('\n')
	}
	sidebar := m.projectSidebar()
	lines := m.projectLines()
	if sidebar == 0 {
		name := "Project: " + m.projects[m.projectSelected].name
		b.WriteString(runewidth.Truncate(name, m.width-1, "") + "\n")
	}
	for row := 0; row < m.projectPage(); row++ {
		if sidebar > 0 {
			label := ""
			if row < len(m.projects) {
				label = "  " + m.projects[row].name
				if row == m.projectSelected {
					label = "> " + m.projects[row].name
				}
			}
			label = runewidth.Truncate(label, sidebar-1, "")
			padding := sidebar - runewidth.StringWidth(label)
			if row == m.projectSelected {
				b.WriteString(m.tint(label, "33"))
			} else {
				b.WriteString(label)
			}
			b.WriteString(strings.Repeat(" ", padding))
		}
		if m.projectScroll+row < len(lines) {
			b.WriteString(lines[m.projectScroll+row])
		}
		b.WriteByte('\n')
	}
	if m.projectStatus != "" {
		b.WriteString(runewidth.Truncate(m.projectStatus, m.width-1, "") + "\n")
	}
	if m.shortView() {
		b.WriteString("↑↓ Project  Enter Open  Esc Back")
	} else if sidebar == 0 {
		b.WriteString("↑↓ Project  Enter Browse  q Back\nPgUp/PgDn README  Yazi: Enter Open")
	} else {
		b.WriteString("Up/Down project  Enter clone & browse  PgUp/PgDn README  q back\nYazi: arrows navigate  Enter open  q return")
	}
	return b.String()
}
