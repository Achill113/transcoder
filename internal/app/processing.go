package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Achill113/transcoder/internal/copier"
	"github.com/Achill113/transcoder/internal/core"
	"github.com/Achill113/transcoder/internal/runner"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	progressBarStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	phaseStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("99")).Bold(true)
	fileStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	logStyle         = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

type ProcessConfig struct {
	Server    string
	Stage     string
	MinSizeGb int64
}

type ProcessingModel struct {
	files          []core.RemoteFile
	currentIndex   int
	phase          ProcessingPhase
	logs           []string
	logViewport    viewport.Model
	progressBar    progress.Model
	currentPercent float64
	copier         copier.Copier
	runner         runner.Runner
	config         ProcessConfig
	done           bool
	successCount   int
	errorCount     int
	errors         []string
	width          int
	height         int
	ready          bool
}

type logMsg string

func NewProcessingModel(files []core.RemoteFile, config ProcessConfig, run runner.Runner, cp copier.Copier) ProcessingModel {
	// Initialize with default viewport
	vp := viewport.New(80, 20)
	vp.SetContent("")

	return ProcessingModel{
		files:        files,
		currentIndex: 0,
		phase:        PhaseDownload,
		logs:         []string{},
		logViewport:  vp,
		progressBar:  progress.New(progress.WithDefaultGradient()),
		copier:       cp,
		runner:       run,
		config:       config,
		ready:        true,
	}
}

func (m ProcessingModel) Init() tea.Cmd {
	if len(m.files) == 0 {
		return func() tea.Msg {
			return AllFilesProcessedMsg{
				SuccessCount: 0,
				ErrorCount:   0,
			}
		}
	}

	// Start processing the first file
	return m.processFile()
}

func (m ProcessingModel) Update(msg tea.Msg) (ProcessingModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		m.logViewport.Width = msg.Width
		m.logViewport.Height = msg.Height - 15

		m.updateLogView()
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		}

	case logMsg:
		m.addLog(string(msg))
		m.updateLogView()
		return m, nil

	case PhaseChangeMsg:
		m.phase = msg.Phase
		m.currentPercent = 0
		m.addLog(fmt.Sprintf("Phase: %s", msg.Phase.String()))
		m.updateLogView()
		return m, nil

	case TranscodeProgressMsg:
		m.currentPercent = msg.Percent / 100.0
		if msg.Percent > 0 && int(msg.Percent)%10 == 0 {
			m.addLog(fmt.Sprintf("Progress: %.0f%%", msg.Percent))
			m.updateLogView()
		}
		return m, nil

	case FileCompleteMsg:
		if msg.Err != nil {
			m.errorCount++
			m.errors = append(m.errors, fmt.Sprintf("%s: %s", m.files[msg.FileIndex].Path, msg.Err.Error()))
			m.addLog(fmt.Sprintf("ERROR: %s", msg.Err))
		} else {
			m.successCount++
			m.addLog(fmt.Sprintf("✓ Completed: %s", m.files[msg.FileIndex].Path))
		}

		m.updateLogView()

		// Move to next file
		m.currentIndex++
		if m.currentIndex >= len(m.files) {
			// All files processed
			m.done = true
			return m, func() tea.Msg {
				return AllFilesProcessedMsg{
					SuccessCount: m.successCount,
					ErrorCount:   m.errorCount,
				}
			}
		}

		// Process next file
		m.phase = PhaseDownload
		m.currentPercent = 0
		return m, m.processFile()

	case AllFilesProcessedMsg:
		m.done = true
		return m, nil
	}

	var cmd tea.Cmd
	m.logViewport, cmd = m.logViewport.Update(msg)
	return m, cmd
}

func (m ProcessingModel) View() string {
	if m.done {
		return m.renderSummary()
	}

	// Header with progress
	header := titleStyle.Render(fmt.Sprintf("Processing Files (%d/%d)", m.currentIndex+1, len(m.files)))

	// Current file
	currentFile := ""
	if m.currentIndex < len(m.files) {
		currentFile = fileStyle.Render(filepath.Base(m.files[m.currentIndex].Path))
	}

	// Phase indicator
	phaseIndicator := phaseStyle.Render(m.phase.String())

	// Progress bar
	progressBar := m.progressBar.ViewAs(m.currentPercent)

	// Log viewer
	logView := m.logViewport.View()

	return fmt.Sprintf("%s\n\nFile: %s\nPhase: %s\n\n%s\n\n%s",
		header,
		currentFile,
		phaseIndicator,
		progressBar,
		logView,
	)
}

func (m ProcessingModel) renderSummary() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Processing Complete"))
	b.WriteString("\n\n")
	b.WriteString(selectedStyle.Render(fmt.Sprintf("✓ Successfully processed: %d files", m.successCount)))
	b.WriteString("\n")

	if m.errorCount > 0 {
		b.WriteString(errorStyle.Render(fmt.Sprintf("✗ Failed: %d files", m.errorCount)))
		b.WriteString("\n\n")
		b.WriteString(errorStyle.Render("Errors:"))
		b.WriteString("\n")
		for _, err := range m.errors {
			b.WriteString(errorStyle.Render(fmt.Sprintf("  - %s", err)))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("Press Ctrl+C to exit"))

	return b.String()
}

func (m *ProcessingModel) addLog(line string) {
	m.logs = append(m.logs, line)

	// Limit log size to prevent memory issues
	if len(m.logs) > 1000 {
		m.logs = m.logs[len(m.logs)-1000:]
	}
}

func (m *ProcessingModel) updateLogView() {
	content := strings.Join(m.logs, "\n")
	m.logViewport.SetContent(content)
	m.logViewport.GotoBottom()
}

// processFile processes a single file through all phases
func (m ProcessingModel) processFile() tea.Cmd {
	fileIndex := m.currentIndex
	file := m.files[fileIndex]

	return func() tea.Msg {
		// Download phase
		localInput, err := m.copier.CopyFrom(m.config.Server, file.Path, m.config.Stage)
		if err != nil {
			return FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("download failed: %w", err),
			}
		}

		// Transcode phase
		localOutput := core.MakeOutputPath(localInput)

		if err := core.Transcode(localInput, localOutput, m.runner); err != nil {
			_ = os.Remove(localOutput)
			return FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("transcode failed: %w", err),
			}
		}

		// Upload phase
		if err := m.copier.CopyTo(m.config.Server, localOutput, filepath.Dir(file.Path)); err != nil {
			return FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("upload failed: %w", err),
			}
		}

		// Cleanup phase
		if err := core.RemoveOriginalFromServer(m.config.Server, file.Path, m.runner); err != nil {
			return FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("cleanup failed: %w", err),
			}
		}

		if err := os.Remove(localInput); err != nil {
			return FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("failed to remove local input file %s: %w", localInput, err),
			}
		}

		if err := os.Remove(localOutput); err != nil {
			return FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("failed to remove local output file %s: %w", localOutput, err),
			}
		}

		return FileCompleteMsg{
			FileIndex: fileIndex,
			Err:       nil,
		}
	}
}
