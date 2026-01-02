package app

import (
	"fmt"

	"github.com/Achill113/transcoder/internal/core"
	"github.com/Achill113/transcoder/internal/runner"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	spinnerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	statusStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

type DiscoveryModel struct {
	spinner   spinner.Model
	server    string
	path      string
	minSizeGb int64
	runner    runner.Runner
	status    string
	err       error
}

func NewDiscoveryModel(server, path string, minSizeGb int64, run runner.Runner) DiscoveryModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = spinnerStyle

	return DiscoveryModel{
		spinner:   s,
		server:    server,
		path:      path,
		minSizeGb: minSizeGb,
		runner:    run,
		status:    "Discovering files...",
	}
}

func (m DiscoveryModel) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		m.discover(),
	)
}

func (m DiscoveryModel) Update(msg tea.Msg) (DiscoveryModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case FilesDiscoveredMsg:
		// Store error if present so View() can display it
		if msg.Err != nil {
			m.err = msg.Err
		}
	}

	return m, nil
}

func (m DiscoveryModel) View() string {
	if m.err != nil {
		return errorStyle.Render(fmt.Sprintf("Error: %s\n\nPress Esc to quit", m.err))
	}

	return fmt.Sprintf(
		"%s %s\n\nServer: %s\nPath: %s\nMin size: %d GB\n\n%s",
		m.spinner.View(),
		titleStyle.Render("Discovering Files"),
		m.server,
		m.path,
		m.minSizeGb,
		statusStyle.Render("This may take a while..."),
	)
}

func (m DiscoveryModel) discover() tea.Cmd {
	return func() tea.Msg {
		files, err := core.DiscoverRemote(m.server, m.path, m.minSizeGb, m.runner)
		if err != nil {
			return FilesDiscoveredMsg{
				Files: nil,
				Err:   err,
			}
		}

		msg := FilesDiscoveredMsg{
			Files: files,
			Err:   nil,
		}

		if len(files) == 0 {
			msg.Err = fmt.Errorf("no files found matching criteria")
		}

		return msg
	}
}
