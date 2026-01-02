package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/Achill113/transcoder/internal/app"
	"github.com/Achill113/transcoder/internal/copier"
	"github.com/joho/godotenv"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	// Load .env file if it exists (ignore error if file doesn't exist)
	_ = godotenv.Load()

	runner := exec.Command
	cp, err := copier.SelectCopier(runner)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	appModel := app.New(runner, cp)

	p := tea.NewProgram(appModel, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
