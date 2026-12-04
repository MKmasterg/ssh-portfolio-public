package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type introStep struct{}
type viewerClosed struct{ err error }

type tour struct {
	sections                       []section
	logo                           []string
	width, height                  int
	selected                       int
	scroll, reveal                 int
	intro, color                   bool
	viewerFailed                   bool
	projects                       []project
	inProjects                     bool
	projectSelected, projectScroll int
	readme, projectStatus          string
}

func nextStep() tea.Cmd {
	return tea.Tick(130*time.Millisecond, func(time.Time) tea.Msg { return introStep{} })
}

func (m tour) Init() tea.Cmd {
	if m.intro {
		return nextStep()
	}
	return nil
}

func (m tour) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.shortView() {
			m.intro = false
		}
		if m.inProjects {
			m.projectScroll = min(m.projectScroll, m.maxProjectScroll())
		}
	case viewerClosed:
		m.viewerFailed = msg.err != nil
		if m.inProjects && msg.err != nil {
			m.projectStatus = "Could not open Yazi. Enter to retry."
		}
	case readmeLoaded:
		if m.inProjects && msg.index == m.projectSelected {
			m.readme = msg.text
			m.projectScroll = 0
		}
	case cloneFinished:
		if msg.err != nil {
			m.projectStatus = msg.err.Error()
		} else {
			m.projectStatus = ""
			return m, openYazi(msg.path)
		}
	case introStep:
		if m.intro {
			m.reveal++
			if m.reveal <= len(m.logo) {
				return m, nextStep()
			}
			m.intro = false
		}
	case tea.KeyMsg:
		key := msg.String()
		if m.inProjects {
			if m.projectStatus == "Preparing clone..." && key != "ctrl+c" {
				return m, nil
			}
			if key == "q" || key == "esc" {
				m.inProjects = false
				return m, nil
			}
			if key == "ctrl+c" {
				return m, tea.Quit
			}
			switch key {
			case "up", "down":
				old := m.projectSelected
				if key == "up" {
					m.projectSelected = max(0, old-1)
				} else {
					m.projectSelected = min(len(m.projects)-1, old+1)
				}
				if old != m.projectSelected {
					m.readme = "Loading README..."
					m.projectStatus = ""
					return m, loadReadme(m.projects[m.projectSelected], m.projectSelected)
				}
			case "enter", "right":
				if m.projectStatus == "Preparing clone..." {
					return m, nil
				}
				m.projectStatus = "Preparing clone..."
				return m, cloneProject(m.projects[m.projectSelected])
			case "pgup":
				m.projectScroll = max(0, m.projectScroll-m.projectPage())
			case "pgdown":
				m.projectScroll = min(m.projectScroll+m.projectPage(), m.maxProjectScroll())
			}
			return m, nil
		}
		if key == "q" || key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.intro {
			if key == "enter" || key == " " || key == "esc" {
				m.intro = false
			}
			return m, nil
		}
		m.viewerFailed = false
		switch key {
		case "up":
			m.selected = max(0, m.selected-1)
			m.scroll = 0
		case "down":
			m.selected = min(len(m.sections)-1, m.selected+1)
			m.scroll = 0
		case "right", "enter":
			file := m.sections[m.selected].file
			if file == "projects/README.txt" && len(m.projects) > 0 {
				m.inProjects = true
				m.projectSelected = 0
				m.projectScroll = 0
				m.readme = "Loading README..."
				return m, loadReadme(m.projects[0], 0)
			}
			path := filepath.Join(portfolio, file)
			if file == "projects/README.txt" && os.Getenv("HOME") == "/home/guest" {
				path = filepath.Join(os.Getenv("HOME"), file)
			}
			return m, openViewer(path, m.color)
		case "pgup":
			m.scroll = max(0, m.scroll-m.page())
		case "pgdown":
			if m.width >= 80 {
				m.scroll += m.page()
			}
		}
	}
	maxScroll := max(0, len(m.details())-m.page())
	m.scroll = min(m.scroll, maxScroll)
	return m, nil
}

func openViewer(file string, color bool) tea.Cmd {
	args := []string{"-N", "-u", "NONE", "-i", "NONE", "-n", "-R", "-M", "-Z",
		"-c", "set showmode ruler laststatus=2",
		"-c", "nnoremap <silent> q :quit<CR>"}
	if color {
		args = append(args, "-S", "/usr/local/share/portfolio/viewer.vim")
	}
	args = append(args, "--", file)
	cmd := exec.Command("/usr/bin/vim", args...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return viewerClosed{err} })
}

func (m tour) page() int {
	return max(1, m.height-6)
}

func (m tour) details() []string {
	width := m.width - 1
	if m.width >= 80 {
		width -= 17
	}
	s := m.sections[m.selected]
	return wrap("File: ~/"+s.file+"\n\n"+s.text, max(1, width))
}
