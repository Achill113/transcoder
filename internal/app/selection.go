package app

import (
	"fmt"
	"strings"

	"github.com/Achill113/transcoder/internal/core"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	selectedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	unselectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	cursorStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	helpStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

type SelectionModel struct {
	files    []core.RemoteFile
	selected map[int]bool
	cursor   int
	viewport viewport.Model
	ready    bool
	width    int
	height   int
}

func NewSelectionModel(files []core.RemoteFile) SelectionModel {
	selected := make(map[int]bool)
	// Select all files by default
	for i := range files {
		selected[i] = true
	}

	// Initialize with default viewport
	vp := viewport.New(80, 20)
	vp.SetContent("")

	return SelectionModel{
		files:    files,
		selected: selected,
		cursor:   0,
		viewport: vp,
		ready:    true,
	}
}

func (m SelectionModel) Init() tea.Cmd {
	m.viewport.SetContent(m.renderFileList())
	return nil
}

func (m SelectionModel) Update(msg tea.Msg) (SelectionModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		m.viewport.Width = msg.Width
		m.viewport.Height = msg.Height - 10
		m.viewport.SetContent(m.renderFileList())

		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--

				m.ensureCursorVisible()
				m.viewport.SetContent(m.renderFileList())
				return m, nil
			}

		case "down", "j":
			if m.cursor < len(m.files)-1 {
				m.cursor++

				m.ensureCursorVisible()
				m.viewport.SetContent(m.renderFileList())
				return m, nil
			}

		case " ":
			// Toggle selection
			m.selected[m.cursor] = !m.selected[m.cursor]

			y := m.viewport.YOffset
			m.viewport.SetContent(m.renderFileList())
			m.viewport.SetYOffset(y)
			return m, nil

		case "a":
			// Select all
			for i := range m.files {
				m.selected[i] = true
			}

			y := m.viewport.YOffset
			m.viewport.SetContent(m.renderFileList())
			m.viewport.SetYOffset(y)
			return m, nil

		case "n":
			// Select none
			for i := range m.files {
				m.selected[i] = false
			}

			y := m.viewport.YOffset
			m.viewport.SetContent(m.renderFileList())
			m.viewport.SetYOffset(y)
			return m, nil

		case "enter":
			// Submit selection
			return m, m.submit()
		}
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

func (m SelectionModel) View() string {
	selectedCount := 0
	for _, sel := range m.selected {
		if sel {
			selectedCount++
		}
	}

	header := titleStyle.Render("Select Files to Process")
	status := helpStyle.Render(fmt.Sprintf("Selected: %d of %d files", selectedCount, len(m.files)))
	help := helpStyle.Render("Space: toggle • a: select all • n: select none • Enter: continue • Esc: quit")

	return fmt.Sprintf("%s\n%s\n\n%s\n\n%s",
		header,
		status,
		m.viewport.View(),
		help,
	)
}

func (m SelectionModel) renderFileList() string {
	var b strings.Builder

	for i, file := range m.files {
		checkbox := "[ ]"
		style := unselectedStyle
		if m.selected[i] {
			checkbox = "[✓]"
			style = selectedStyle
		}

		cursor := "  "
		if i == m.cursor {
			cursor = cursorStyle.Render("> ")
		}

		line := fmt.Sprintf("%s%s %s", cursor, checkbox, file.Path)
		b.WriteString(style.Render(line))
		b.WriteString("\n")
	}

	return b.String()
}

func (m SelectionModel) submit() tea.Cmd {
	return func() tea.Msg {
		var selectedFiles []core.RemoteFile
		for i, file := range m.files {
			if m.selected[i] {
				selectedFiles = append(selectedFiles, file)
			}
		}

		return SelectionCompleteMsg{
			SelectedFiles: selectedFiles,
		}
	}
}

func (m *SelectionModel) ensureCursorVisible() {
	top := m.viewport.YOffset
	bottom := top + m.viewport.Height - 1

	if m.cursor < top {
		m.viewport.SetYOffset(m.cursor)
	} else if m.cursor > bottom {
		m.viewport.SetYOffset(m.cursor - (m.viewport.Height - 1))
	}
}
