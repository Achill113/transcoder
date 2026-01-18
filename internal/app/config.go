package app

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	focusedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	blurredStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99"))
)

type ConfigModel struct {
	inputs     []textinput.Model
	focusIndex int
	err        string
}

const (
	serverInput = iota
	pathInput
	stageInput
	minSizeInput
)

func NewConfigModel() ConfigModel {
	m := ConfigModel{
		inputs: make([]textinput.Model, 4),
	}

	// Server input
	m.inputs[serverInput] = textinput.New()
	m.inputs[serverInput].Placeholder = "user@host"
	m.inputs[serverInput].Focus()
	m.inputs[serverInput].CharLimit = 100
	m.inputs[serverInput].Width = 50
	m.inputs[serverInput].Prompt = "Server: "
	m.inputs[serverInput].PromptStyle = focusedStyle
	// Prepopulate from environment variable if set
	if server := os.Getenv("SERVER"); server != "" {
		m.inputs[serverInput].SetValue(server)
	}

	// Path input
	m.inputs[pathInput] = textinput.New()
	m.inputs[pathInput].Placeholder = "/path/to/media"
	m.inputs[pathInput].CharLimit = 200
	m.inputs[pathInput].Width = 50
	m.inputs[pathInput].Prompt = "Path:   "

	// Stage input
	m.inputs[stageInput] = textinput.New()
	m.inputs[stageInput].Placeholder = os.TempDir()
	m.inputs[stageInput].CharLimit = 200
	m.inputs[stageInput].Width = 50
	m.inputs[stageInput].Prompt = "Stage:  "
	// Prepopulate from environment variable if set
	if stage := os.Getenv("STAGE"); stage != "" {
		m.inputs[stageInput].SetValue(stage)
	}

	// Min size input
	m.inputs[minSizeInput] = textinput.New()
	m.inputs[minSizeInput].Placeholder = "5"
	m.inputs[minSizeInput].CharLimit = 5
	m.inputs[minSizeInput].Width = 50
	m.inputs[minSizeInput].Prompt = "Min GB: "

	return m
}

func (m ConfigModel) Init() tea.Cmd {
	return textinput.Blink
}

func (m ConfigModel) Update(msg tea.Msg) (ConfigModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit

		case "tab", "shift+tab", "enter", "up", "down":
			s := msg.String()

			// Submit on enter
			if s == "enter" && m.focusIndex == len(m.inputs) {
				return m, m.submit()
			}

			// Cycle inputs
			if s == "up" || s == "shift+tab" {
				m.focusIndex--
			} else {
				m.focusIndex++
			}

			if m.focusIndex > len(m.inputs) {
				m.focusIndex = 0
			} else if m.focusIndex < 0 {
				m.focusIndex = len(m.inputs)
			}

			cmds := make([]tea.Cmd, len(m.inputs))
			for i := 0; i < len(m.inputs); i++ {
				if i == m.focusIndex {
					cmds[i] = m.inputs[i].Focus()
					m.inputs[i].PromptStyle = focusedStyle
					m.inputs[i].TextStyle = focusedStyle
				} else {
					m.inputs[i].Blur()
					m.inputs[i].PromptStyle = blurredStyle
					m.inputs[i].TextStyle = blurredStyle
				}
			}

			return m, tea.Batch(cmds...)
		}
	}

	// Update all text inputs
	cmd := m.updateInputs(msg)
	return m, cmd
}

func (m *ConfigModel) updateInputs(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, len(m.inputs))

	for i := range m.inputs {
		m.inputs[i], cmds[i] = m.inputs[i].Update(msg)
	}

	return tea.Batch(cmds...)
}

func (m ConfigModel) View() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Transcoder Configuration"))
	b.WriteString("\n\n")

	for i := range m.inputs {
		b.WriteString(m.inputs[i].View())
		if i < len(m.inputs)-1 {
			b.WriteRune('\n')
		}
	}

	button := blurredStyle.Render("[ Submit ]")
	if m.focusIndex == len(m.inputs) {
		button = focusedStyle.Render("[ Submit ]")
	}
	fmt.Fprintf(&b, "\n\n%s\n\n", button)

	if m.err != "" {
		b.WriteString(errorStyle.Render(fmt.Sprintf("Error: %s", m.err)))
		b.WriteString("\n\n")
	}

	b.WriteString(blurredStyle.Render("Tab/Shift+Tab: navigate • Enter: submit • Esc: quit"))

	return b.String()
}

func (m ConfigModel) submit() tea.Cmd {
	return func() tea.Msg {
		// Validate inputs
		server := strings.TrimSpace(m.inputs[serverInput].Value())
		path := strings.TrimSpace(m.inputs[pathInput].Value())
		stage := strings.TrimSpace(m.inputs[stageInput].Value())
		minSizeStr := strings.TrimSpace(m.inputs[minSizeInput].Value())

		if server == "" {
			return ErrorMsg{Err: fmt.Errorf("server is required")}
		}
		if path == "" {
			return ErrorMsg{Err: fmt.Errorf("path is required")}
		}

		// Use default stage if empty
		if stage == "" {
			stage = os.TempDir()
		}

		// Parse min size
		minSizeGb := int64(5)
		if minSizeStr != "" {
			val, err := strconv.ParseInt(minSizeStr, 10, 64)
			if err != nil {
				return ErrorMsg{Err: fmt.Errorf("min size must be a number")}
			}
			minSizeGb = val
		}

		return ConfigCompleteMsg{
			Server:    server,
			Path:      path,
			Stage:     stage,
			MinSizeGb: minSizeGb,
		}
	}
}
