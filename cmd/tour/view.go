package main

import (
	"regexp"
	"strings"

	"github.com/mattn/go-runewidth"
)

func wrap(text string, width int) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		for runewidth.StringWidth(line) > width {
			clipped := runewidth.Truncate(line, width, "")
			if clipped == "" {
				break
			}
			if space := strings.LastIndexByte(clipped, ' '); space > 0 {
				clipped = clipped[:space]
			}
			lines = append(lines, clipped)
			line = strings.TrimLeft(line[len(clipped):], " ")
		}
		lines = append(lines, line)
	}
	return lines
}

func (m tour) tint(text, code string) string {
	if !m.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// Highlight after wrapping so escape sequences do not affect the layout.
var portfolioTerms = regexp.MustCompile(`Amirkabir University of Technology|Tehran Polytechnic|Mohammadsaleh \(Saleh\) Molazade|Divar|Computer Science student|Software engineer|software engineering intern|teaching assistant|Bandit Wargame Solutions|Shopping Mall System|E2EE Messenger|Coffee Market Place|Kubernetes|Docker|Python|Java Swing|Java|C\+\+|Bash|Linux|Django|GitHub|LinkedIn|Email|Git|Go|AI|C`)

func (m tour) highlight(line string) string {
	if !m.color {
		return line
	}
	var out strings.Builder
	end := 0
	for _, match := range portfolioTerms.FindAllStringIndex(line, -1) {
		start, stop := match[0], match[1]
		if start > 0 && isWordByte(line[start-1]) || stop < len(line) && isWordByte(line[stop]) {
			continue
		}
		word := line[start:stop]
		code := "1;36"
		switch word {
		case "Amirkabir University of Technology", "Tehran Polytechnic", "Mohammadsaleh (Saleh) Molazade", "Divar":
			code = "1;35"
		case "Computer Science student", "Software engineer", "software engineering intern", "teaching assistant":
			code = "1;33"
		case "Bandit Wargame Solutions", "Shopping Mall System", "E2EE Messenger", "Coffee Market Place":
			code = "1;32"
		}
		out.WriteString(line[end:start])
		out.WriteString(m.tint(word, code))
		end = stop
	}
	out.WriteString(line[end:])
	return out.String()
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

func (m tour) menu(index int) string {
	if index >= len(m.sections) {
		return ""
	}
	s := m.sections[index]
	if index == m.selected {
		return m.tint("> "+s.title, "33")
	}
	return "  " + s.title
}

func (m tour) shortView() bool {
	return m.height > 0 && m.height < 12
}

func (m tour) View() string {
	if m.width < 40 || m.height < 6 {
		return runewidth.Truncate("Resize terminal or press q to quit", max(1, m.width-1), "")
	}
	if m.inProjects {
		return m.projectView()
	}
	if m.shortView() {
		visible := m.height - 2
		first := max(0, m.selected-visible+1)
		var view strings.Builder
		view.WriteString(m.tint("MKmaster / Portfolio", "36") + "\n")
		for row := first; row < min(first+visible, len(m.sections)); row++ {
			view.WriteString(m.menu(row) + "\n")
		}
		if m.viewerFailed {
			view.WriteString("Could not open Vim. Enter to retry.")
		} else {
			view.WriteString("↑↓ Choose  Enter Open  q Quit")
		}
		return view.String()
	}
	if m.intro {
		logo := m.tint(strings.Join(m.logo[:min(m.reveal, len(m.logo))], "\n"), "1;36")
		title := ""
		if m.reveal >= len(m.logo) {
			title = "\n" + m.tint("MKmaster / Terminal portfolio", "36")
		}
		return logo + title + "\n\nEnter / Space / Esc to skip"
	}
	var view strings.Builder
	view.WriteString(m.tint("MKmaster / Portfolio", "36") + "\n\n")
	details := m.details()
	for row := 0; row < m.page(); row++ {
		switch {
		case m.width >= 80:
			menu := m.menu(row)
			padding := 17
			if row < len(m.sections) {
				padding -= runewidth.StringWidth(m.sections[row].title) + 2
			}
			view.WriteString(menu + strings.Repeat(" ", padding))
			if m.scroll+row < len(details) {
				view.WriteString(m.highlight(details[m.scroll+row]))
			}
		default:
			view.WriteString(m.menu(row))
		}
		view.WriteByte('\n')
	}
	view.WriteString("\n")
	switch {
	case m.viewerFailed:
		view.WriteString("Could not open Vim. Enter to retry.")
	case m.width >= 80:
		view.WriteString("Up/Down select  Enter/Right open in Vim  PgUp/PgDn scroll  q quit")
	default:
		view.WriteString("Up/Down select  Enter opens Vim  q quit")
	}
	view.WriteString("\nVim: v select  Esc clear  q return")
	return view.String()
}
