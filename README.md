# Transcoder

[![CI/CD](https://github.com/Achill113/transcoder/actions/workflows/ci.yml/badge.svg)](https://github.com/Achill113/transcoder/actions/workflows/ci.yml)

A Terminal User Interface (TUI) application for transcoding video files on remote servers. Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), this tool provides an interactive way to discover, select, and transcode MKV files to H.265 format.

<img width="1901" height="1030" alt="image" src="https://github.com/user-attachments/assets/edf211f5-e95d-48eb-9ae2-86e10aa45933" />

## Features

- **Interactive TUI**: Beautiful terminal interface with real-time progress tracking
- **Remote Server Support**: Works seamlessly with SSH-accessible servers
- **Smart File Discovery**: Automatically finds MKV files above a specified size threshold
- **Selective Processing**: Choose which files to transcode with an interactive file selector
- **Progress Tracking**: Real-time progress bars for download, transcode, and upload phases
- **Automatic Cleanup**: Removes original files after successful transcoding
- **H.265 Encoding**: 1080p H.265 output. On Linux, ffmpeg runs the whole pipeline (decode, scale, HDR tone-mapping, encode) on the GPU via VAAPI; elsewhere it uses HandBrake's VCN 1080p preset

## Prerequisites

- Go 1.24.0 or higher
- **Linux:** `ffmpeg` and `ffprobe` built with VAAPI and libplacebo, plus a VAAPI-capable GPU (AMD/Mesa tested)
- **Windows/macOS:** [HandBrakeCLI](https://handbrake.fr/downloads2.php) installed and available in PATH
- SSH access to the remote server
- `rsync` for file transfers (or `scp` as fallback)

## Installation

```bash
go install github.com/Achill113/transcoder/cmd/transcoder@latest
```

Or build from source:

```bash
git clone https://github.com/Achill113/transcoder.git
cd transcoder
go build -o transcoder ./cmd/transcoder
```

## Usage

Simply run the application:

```bash
transcoder
```

You'll be guided through an interactive workflow:

### 1. Configuration
Enter the following details:
- **Server**: SSH connection string (e.g., `user@host`)
- **Path**: Remote directory to scan for media files
- **Stage**: Local staging directory (defaults to temp directory)
- **Min GB**: Minimum file size in GB to include (defaults to 5)

### 2. Discovery
The application scans the remote server for MKV files matching your criteria.

### 3. Selection
Choose which files to transcode using the interactive file selector.

### 4. Processing
Watch real-time progress as files are:
1. **Downloaded** from the remote server
2. **Transcoded** to H.265 format
3. **Uploaded** back to the server
4. **Cleaned up** (original files removed)

## How It Works

1. **File Discovery**: Connects to your server via SSH and searches for `.mkv` files larger than the specified threshold
2. **Download**: Uses rsync/scp to transfer files to your local staging directory
3. **Transcode**: Converts to 1080p H.265 with one audio track (English if present). On Linux this uses ffmpeg on the GPU, tone-maps HDR/Dolby Vision to SDR, and re-encodes audio Fire TV can't play directly (DTS, TrueHD, …) to AC-3 5.1; elsewhere it uses HandBrakeCLI with the "H.265 VCN 1080p" preset
4. **Upload**: Transfers the transcoded file back to the original directory on the server
5. **Cleanup**: Removes both the original remote file and local temporary files

## Development

### Running Tests

```bash
go test ./...
```

### Project Structure

```
.
├── cmd/
│   └── transcoder/       # Main application entry point
├── internal/
│   ├── app/              # TUI application logic
│   ├── copier/           # File transfer (rsync/scp)
│   ├── core/             # Core transcoding logic
│   └── runner/           # Command execution wrapper
└── go.mod
```

## Configuration

On Linux the encode settings live in `internal/core/ffmpeg.go` (`videoQP`, `maxWidth`/`maxHeight`, `directPlayAudio`). The GPU with the most VRAM is used; set `TRANSCODER_VAAPI_DEVICE=/dev/dri/renderD129` (for example) to pick another.

On other platforms the application uses HandBrake's "H.265 VCN 1080p" preset. To modify it, edit the `preset` constant in `internal/core/core.go`.
