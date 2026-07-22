package app

import (
	"context"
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
	ctx            context.Context
	cancel         context.CancelFunc
}

type logMsg string

func NewProcessingModel(files []core.RemoteFile, config ProcessConfig, run runner.Runner, cp copier.Copier) ProcessingModel {
	// Initialize with default viewport
	vp := viewport.New(80, 20)
	vp.SetContent("")

	ctx, cancel := context.WithCancel(context.Background())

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
		ctx:          ctx,
		cancel:       cancel,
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

		// Reserve space for:
		// - Progress section: 9 lines (title + file + phase + progress + padding + borders)
		// - Console section: remaining height with borders and title
		// - Margins and spacing: 2 lines
		progressSectionHeight := 9
		spacing := 2

		// Viewport should fit inside the border
		m.logViewport.Width = msg.Width - 4                                     // Account for border padding
		m.logViewport.Height = msg.Height - progressSectionHeight - spacing - 5 // Account for borders, title, and spacing

		m.updateLogView()
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			// Cancel any running operations
			if m.cancel != nil {
				m.cancel()
			}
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
		if msg.ContinueCmd != nil {
			return m, msg.ContinueCmd
		}
		return m, nil

	case CopyProgressMsg:
		// Only update progress if we have a valid percentage
		if msg.Percent > 0 {
			m.currentPercent = msg.Percent / 100.0
		}
		if msg.Line != "" {
			m.addLog(msg.Line)
			m.updateLogView()
		}
		if msg.ContinueCmd != nil {
			return m, msg.ContinueCmd
		}
		return m, nil

	case TranscodeProgressMsg:
		// Only update progress if we have a valid percentage
		if msg.Percent > 0 {
			m.currentPercent = msg.Percent / 100.0
		}
		if msg.Line != "" {
			// Build enhanced log line with progress details
			logLine := msg.Line
			var progressInfo []string

			if msg.Percent > 0 {
				progressInfo = append(progressInfo, fmt.Sprintf("%.2f%%", msg.Percent))
			}
			if msg.FPS > 0 {
				progressInfo = append(progressInfo, fmt.Sprintf("%.2f fps", msg.FPS))
			}
			if msg.AvgFPS > 0 {
				progressInfo = append(progressInfo, fmt.Sprintf("avg %.2f fps", msg.AvgFPS))
			}
			if msg.ETA != "" {
				progressInfo = append(progressInfo, fmt.Sprintf("ETA %s", msg.ETA))
			}

			if len(progressInfo) > 0 {
				logLine = fmt.Sprintf("%s  [%s]", msg.Line, strings.Join(progressInfo, ", "))
			}

			m.addLog(logLine)
			m.updateLogView()
		}
		if msg.ContinueCmd != nil {
			return m, msg.ContinueCmd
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

	// Progress Section with rounded border
	header := titleStyle.Render(fmt.Sprintf("Processing Files (%d/%d)", m.currentIndex+1, len(m.files)))

	currentFile := ""
	if m.currentIndex < len(m.files) {
		currentFile = fileStyle.Render(filepath.Base(m.files[m.currentIndex].Path))
	}

	phaseIndicator := phaseStyle.Render(m.phase.String())
	progressBar := m.progressBar.ViewAs(m.currentPercent)

	progressContent := fmt.Sprintf("%s\n\nFile: %s\nPhase: %s\n\n%s",
		header,
		currentFile,
		phaseIndicator,
		progressBar,
	)

	progressBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("99")).
		Padding(0, 1).
		Width(m.width - 2).
		Render(progressContent)

	// Console Output Section with rounded border
	consoleTitle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Bold(true).
		Render("Console Output")

	consoleContent := fmt.Sprintf("%s\n%s", consoleTitle, m.logViewport.View())

	logBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(0, 1).
		Width(m.width - 2).
		Height(m.logViewport.Height + 3). // +3 for border and title
		Render(consoleContent)

	// Combine sections vertically
	return lipgloss.JoinVertical(lipgloss.Left, progressBox, logBox)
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

	// Create a channel for progress messages
	msgChan := make(chan tea.Msg, 100)

	// Create a listener function that captures the msgChan
	var listenForMessages func() tea.Msg
	listenForMessages = func() tea.Msg {
		msg, ok := <-msgChan
		if !ok {
			return nil
		}

		// Wrap messages with continuation command
		switch m := msg.(type) {
		case PhaseChangeMsg:
			m.ContinueCmd = listenForMessages
			return m
		case CopyProgressMsg:
			m.ContinueCmd = listenForMessages
			return m
		case TranscodeProgressMsg:
			m.ContinueCmd = listenForMessages
			return m
		default:
			return msg
		}
	}

	// Start processing in a goroutine
	go func() {
		defer close(msgChan)

		// Download phase
		msgChan <- PhaseChangeMsg{Phase: PhaseDownload}
		localInput, err := m.copier.CopyFrom(m.config.Server, file.Path, m.config.Stage, func(line string) {
			percent, ok := ParseRsyncProgress(line)
			if !ok {
				percent = 0
			}
			msgChan <- CopyProgressMsg{Line: line, Percent: percent}
		})
		if err != nil {
			msgChan <- FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("download failed: %w", err),
			}
			return
		}

		// Transcode phase
		msgChan <- PhaseChangeMsg{Phase: PhaseTranscode}
		localOutput := core.MakeOutputPath(localInput)

		// Create progress tracker for HandBrake frame-based progress
		progressTracker := NewHandBrakeProgressTracker()

		if err := core.Transcode(m.ctx, localInput, localOutput, m.runner, func(line string) {
			details := progressTracker.ParseProgressDetails(line)
			msgChan <- TranscodeProgressMsg{
				Line:    line,
				Percent: details.Percent,
				FPS:     details.FPS,
				AvgFPS:  details.AvgFPS,
				ETA:     details.ETA,
			}
		}); err != nil {
			_ = os.Remove(localOutput)
			msgChan <- FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("transcode failed: %w", err),
			}
			return
		}

		// Upload phase
		msgChan <- PhaseChangeMsg{Phase: PhaseUpload}
		if err := m.copier.CopyTo(m.config.Server, localOutput, filepath.Dir(file.Path), func(line string) {
			percent, ok := ParseRsyncProgress(line)
			if !ok {
				percent = 0
			}
			msgChan <- CopyProgressMsg{Line: line, Percent: percent}
		}); err != nil {
			msgChan <- FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("upload failed: %w", err),
			}
			return
		}

		// Cleanup phase
		msgChan <- PhaseChangeMsg{Phase: PhaseCleanup}
		if err := core.RemoveOriginalFromServer(m.config.Server, file.Path, m.runner); err != nil {
			_ = os.Remove(localInput)
			_ = os.Remove(localOutput)
			msgChan <- FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("cleanup failed: %w", err),
			}
			return
		}

		if err := os.Remove(localInput); err != nil {
			msgChan <- FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("failed to remove local input file %s: %w", localInput, err),
			}
			return
		}

		if err := os.Remove(localOutput); err != nil {
			msgChan <- FileCompleteMsg{
				FileIndex: fileIndex,
				Err:       fmt.Errorf("failed to remove local output file %s: %w", localOutput, err),
			}
			return
		}

		msgChan <- FileCompleteMsg{
			FileIndex: fileIndex,
			Err:       nil,
		}
	}()

	// Return the listener as a tea.Cmd
	return listenForMessages
}
