package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const portfolio = "/portfolio"

type section struct {
	title, file, text string
}

func readText(file string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r == '\n' || !unicode.IsControl(r):
			return r
		default:
			return -1
		}
	}, string(data)), "\n"), nil
}

func loadSections() ([]section, error) {
	sections := []section{
		{title: "About", file: "about.txt"},
		{title: "Projects", file: "projects/README.txt"},
		{title: "Skills", file: "technology.txt"},
		{title: "Contact", file: "contact.txt"},
		{title: "Downloads", file: "assets/README.txt"},
	}
	for i := range sections {
		s := &sections[i]
		var err error
		path := filepath.Join(portfolio, s.file)
		if s.file == "projects/README.txt" && os.Getenv("HOME") == "/home/guest" {
			path = filepath.Join(os.Getenv("HOME"), s.file)
		}
		s.text, err = readText(path)
		if err != nil {
			return nil, err
		}
		// The shell files start with an ASCII heading. The tour supplies its own.
		if strings.HasPrefix(s.text, " ") {
			if _, body, ok := strings.Cut(s.text, "\n\n"); ok {
				s.text = body
			}
		}
	}
	downloads := &sections[len(sections)-1]
	for _, name := range []string{"cv.pdf", "portrait.jpg"} {
		info, err := os.Stat(filepath.Join(portfolio, "assets", name))
		if err != nil {
			return nil, err
		}
		downloads.text = fmt.Sprintf("%s  %d bytes\n%s", name, info.Size(), downloads.text)
	}
	return sections, nil
}
