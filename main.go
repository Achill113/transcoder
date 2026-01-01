package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/Achill113/transcoder/copier"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	runner := exec.Command
	cp, err := copier.SelectCopier(runner)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	app := NewApp(runner, cp)

	p := tea.NewProgram(app, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
