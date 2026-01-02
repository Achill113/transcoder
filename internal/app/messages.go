package app

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Achill113/transcoder/internal/core"
)

// ProcessingPhase represents the current phase of file processing
type ProcessingPhase int

const (
	PhaseDownload ProcessingPhase = iota
	PhaseTranscode
	PhaseUpload
	PhaseCleanup
)

func (p ProcessingPhase) String() string {
	switch p {
	case PhaseDownload:
		return "Downloading"
	case PhaseTranscode:
		return "Transcoding"
	case PhaseUpload:
		return "Uploading"
	case PhaseCleanup:
		return "Cleaning up"
	default:
		return "Unknown"
	}
}

// ConfigCompleteMsg is sent when the user completes the configuration form
type ConfigCompleteMsg struct {
	Server    string
	Path      string
	Stage     string
	MinSizeGb int64
}

// FilesDiscoveredMsg is sent when file discovery completes
type FilesDiscoveredMsg struct {
	Files []core.RemoteFile
	Err   error
}

// SelectionCompleteMsg is sent when the user finishes selecting files
type SelectionCompleteMsg struct {
	SelectedFiles []core.RemoteFile
}

// PhaseChangeMsg is sent when processing moves to a new phase
type PhaseChangeMsg struct {
	Phase      ProcessingPhase
	ContinueCmd func() tea.Msg
}

// CopyProgressMsg is sent during file copy operations
type CopyProgressMsg struct {
	Line        string
	Percent     float64
	ContinueCmd func() tea.Msg
}

// TranscodeProgressMsg is sent during transcoding
type TranscodeProgressMsg struct {
	Line        string
	Percent     float64
	FPS         float64
	AvgFPS      float64
	ETA         string
	ContinueCmd func() tea.Msg
}

// FileCompleteMsg is sent when a file finishes processing
type FileCompleteMsg struct {
	FileIndex int
	Err       error
}

// AllFilesProcessedMsg is sent when all files are done
type AllFilesProcessedMsg struct {
	SuccessCount int
	ErrorCount   int
}

// ErrorMsg is sent when an error occurs
type ErrorMsg struct {
	Err error
}
