// Tour lets visitors explore the portfolio from an interactive guest terminal.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/xo/terminfo"
	"golang.org/x/term"
)

func main() {
	noAnimation := flag.Bool("no-animation", false, "open the portfolio without the animated intro")
	flag.Parse()

	sections, err := loadSections()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot read portfolio:", err)
		os.Exit(1)
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) ||
		os.Getenv("TERM") == "" || os.Getenv("TERM") == "dumb" {
		fmt.Println("MKmaster / Portfolio")
		for _, s := range sections {
			fmt.Printf("  %-10s ~/%s\n", s.title, s.file)
		}
		return
	}
	logo, err := readText("/usr/local/share/portfolio/logo.txt")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot read logo:", err)
		os.Exit(1)
	}
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		width, height = 80, 24
	}
	capabilities, err := terminfo.LoadFromEnv()
	color := err == nil && capabilities.Nums[terminfo.MaxColors] > 0 && os.Getenv("NO_COLOR") == ""
	projects, _ := readProjects("/etc/portfolio/projects.tsv")
	model := tour{
		projects: projects,
		sections: sections, logo: strings.Split(logo, "\n"),
		width: width, height: height, intro: !*noAnimation && width >= 40 && height >= 12,
		color: color,
	}
	if _, err := tea.NewProgram(model, tea.WithAltScreen(), tea.WithoutBracketedPaste()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Cannot start tour:", err)
		os.Exit(1)
	}
}
