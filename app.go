package main

import (
	"github.com/Achill113/transcoder/copier"
	"github.com/Achill113/transcoder/runner"
	tea "github.com/charmbracelet/bubbletea"
)

type Screen int

const (
	ScreenConfig Screen = iota
	ScreenDiscovery
	ScreenSelection
	ScreenProcessing
)

type AppModel struct {
	screen          Screen
	configModel     ConfigModel
	discoveryModel  DiscoveryModel
	selectionModel  SelectionModel
	processingModel ProcessingModel
	runner          runner.Runner
	copier          copier.Copier
	width           int
	height          int

	// Store config for later use
	config ProcessConfig
}

func NewApp(run runner.Runner, cp copier.Copier) AppModel {
	return AppModel{
		screen:      ScreenConfig,
		configModel: NewConfigModel(),
		runner:      run,
		copier:      cp,
	}
}

func (m AppModel) Init() tea.Cmd {
	return m.configModel.Init()
}

func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height

		// Propagate to current screen
		switch m.screen {
		case ScreenConfig:
			var cmd tea.Cmd
			m.configModel, cmd = m.configModel.Update(msg)
			return m, cmd
		case ScreenDiscovery:
			var cmd tea.Cmd
			m.discoveryModel, cmd = m.discoveryModel.Update(msg)
			return m, cmd
		case ScreenSelection:
			var cmd tea.Cmd
			m.selectionModel, cmd = m.selectionModel.Update(msg)
			return m, cmd
		case ScreenProcessing:
			var cmd tea.Cmd
			m.processingModel, cmd = m.processingModel.Update(msg)
			return m, cmd
		}

	case ConfigCompleteMsg:
		// Store config
		m.config = ProcessConfig{
			Server:    msg.Server,
			Stage:     msg.Stage,
			MinSizeGb: msg.MinSizeGb,
		}

		// Transition to discovery
		m.screen = ScreenDiscovery
		m.discoveryModel = NewDiscoveryModel(msg.Server, msg.Path, msg.MinSizeGb, m.runner)

		// Send initial window size if we have it
		cmds := []tea.Cmd{m.discoveryModel.Init()}
		if m.width > 0 && m.height > 0 {
			cmds = append(cmds, func() tea.Msg {
				return tea.WindowSizeMsg{Width: m.width, Height: m.height}
			})
		}
		return m, tea.Batch(cmds...)

	case FilesDiscoveredMsg:
		if msg.Err != nil {
			// Show error and return to config
			// For now, just quit
			return m, tea.Quit
		}

		if len(msg.Files) == 0 {
			// No files found, quit
			return m, tea.Quit
		}

		// Transition to selection
		m.screen = ScreenSelection
		m.selectionModel = NewSelectionModel(msg.Files)

		// Send initial window size if we have it
		cmds := []tea.Cmd{m.selectionModel.Init()}
		if m.width > 0 && m.height > 0 {
			cmds = append(cmds, func() tea.Msg {
				return tea.WindowSizeMsg{Width: m.width, Height: m.height}
			})
		}
		return m, tea.Batch(cmds...)

	case SelectionCompleteMsg:
		if len(msg.SelectedFiles) == 0 {
			// No files selected, quit
			return m, tea.Quit
		}

		// Transition to processing
		m.screen = ScreenProcessing
		m.processingModel = NewProcessingModel(msg.SelectedFiles, m.config, m.runner, m.copier)

		// Send initial window size if we have it
		cmds := []tea.Cmd{m.processingModel.Init()}
		if m.width > 0 && m.height > 0 {
			cmds = append(cmds, func() tea.Msg {
				return tea.WindowSizeMsg{Width: m.width, Height: m.height}
			})
		}
		return m, tea.Batch(cmds...)

	case AllFilesProcessedMsg:
		// Stay on processing screen to show summary
		// User can quit with Ctrl+C
		return m, nil

	case ErrorMsg:
		// Handle errors
		// For now, just propagate to current screen
		// Could show error dialog here
		break
	}

	// Delegate to current screen
	switch m.screen {
	case ScreenConfig:
		var cmd tea.Cmd
		m.configModel, cmd = m.configModel.Update(msg)
		return m, cmd

	case ScreenDiscovery:
		var cmd tea.Cmd
		m.discoveryModel, cmd = m.discoveryModel.Update(msg)
		return m, cmd

	case ScreenSelection:
		var cmd tea.Cmd
		m.selectionModel, cmd = m.selectionModel.Update(msg)
		return m, cmd

	case ScreenProcessing:
		var cmd tea.Cmd
		m.processingModel, cmd = m.processingModel.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m AppModel) View() string {
	switch m.screen {
	case ScreenConfig:
		return m.configModel.View()
	case ScreenDiscovery:
		return m.discoveryModel.View()
	case ScreenSelection:
		return m.selectionModel.View()
	case ScreenProcessing:
		return m.processingModel.View()
	}

	return ""
}
