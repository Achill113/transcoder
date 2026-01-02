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
- **H.265 Encoding**: Uses HandBrake's VCN 1080p preset for efficient compression

## Prerequisites

- Go 1.24.0 or higher
- [HandBrakeCLI](https://handbrake.fr/downloads2.php) installed and available in PATH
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

### Interactive TUI Mode

Simply run the application:

```bash
transcoder
```

You'll be guided through an interactive workflow:

#### 1. Configuration
Enter the following details:
- **Server**: SSH connection string (e.g., `user@host`)
- **Path**: Remote directory to scan for media files
- **Stage**: Local staging directory (defaults to temp directory)
- **Min GB**: Minimum file size in GB to include (defaults to 5)

**Tip**: Set environment variables to prepopulate fields and configure transcoding:

```bash
export SERVER="user@media-server"
export STAGE="/tmp/transcoder"
export PRESET="H.265 NVENC 1080p"  # Optional: defaults to "H.265 VCN 1080p"
transcoder
```

#### 2. Discovery
The application scans the remote server for MKV files matching your criteria.

#### 3. Selection
Choose which files to transcode using the interactive file selector.

#### 4. Processing
Watch real-time progress as files are:
1. **Downloaded** from the remote server
2. **Transcoded** to H.265 format
3. **Uploaded** back to the server
4. **Cleaned up** (original files removed)

### Background Subscriber Mode

For automated processing, use the RabbitMQ subscriber that runs continuously in the background:

```bash
subscribe
```

#### Environment Variables

The subscriber requires the following environment variables:

- `QUEUE_URL`: RabbitMQ connection URL (required, e.g., `amqp://guest:guest@localhost:5672/`)
- `QUEUE_NAME`: Name of the queue to consume from (defaults to `transcode_jobs`)
- `SERVER`: SSH connection string (required, e.g., `user@host`)
- `STAGE`: Local staging directory (optional, defaults to system temp directory)
- `PRESET`: HandBrake preset to use (optional, defaults to `H.265 VCN 1080p`)

#### Example

```bash
export QUEUE_URL="amqp://guest:guest@localhost:5672/"
export QUEUE_NAME="transcode_jobs"
export SERVER="user@media-server"
export STAGE="/tmp/transcoder"
export PRESET="H.265 NVENC 1080p"  # Optional

subscribe
```

#### Message Format

The subscriber expects JSON messages with the following structure:

```json
{
  "media_type": "video",
  "title": "My Video",
  "path": "/remote/path/to/video.mkv",
  "source": "library",
  "timestamp": "2024-01-01T00:00:00Z"
}
```

#### How It Works

1. Connects to RabbitMQ and listens for transcode jobs
2. Processes one job at a time (QoS prefetch = 1)
3. For each job:
   - Downloads the file from the remote server
   - Transcodes to H.265 format
   - Uploads back to the remote server
   - Removes the original file
   - Cleans up local temporary files
4. Acknowledges successful jobs or requeues failed jobs for retry

## How It Works

1. **File Discovery**: Connects to your server via SSH and searches for `.mkv` files larger than the specified threshold
2. **Download**: Uses rsync/scp to transfer files to your local staging directory
3. **Transcode**: Converts files using HandBrakeCLI with the "H.265 VCN 1080p" preset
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
│   ├── transcoder/       # Interactive TUI application
│   └── subscribe/        # Background RabbitMQ subscriber
├── internal/
│   ├── app/              # TUI application logic
│   ├── copier/           # File transfer (rsync/scp)
│   ├── core/             # Core transcoding logic
│   └── runner/           # Command execution wrapper
└── go.mod
```

## Configuration

The application uses HandBrake's "H.265 VCN 1080p" preset by default. You can override this by setting the `PRESET` environment variable:

```bash
export PRESET="H.265 NVENC 1080p"
```

To see available presets, run:

```bash
HandBrakeCLI --preset-list
```
