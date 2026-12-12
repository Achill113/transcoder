package core

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Achill113/transcoder/internal/copier"
	"github.com/Achill113/transcoder/internal/runner"
)

// preset is the HandBrake preset used on non-Linux systems.
const preset = "H.265 VCN 1080p"

type RemoteFile struct {
	Path string
}

func logf(format string, args ...any) {
	ts := time.Now().Format("15:04:05")
	fmt.Printf("[%s] %s\n", ts, fmt.Sprintf(format, args...))
}

func Run(
	ctx context.Context,
	server string,
	remoteRoot string,
	localStage string,
	minSizeGb int64,
	dryRun bool,
	run runner.Runner,
	copier copier.Copier,
) error {
	files, err := DiscoverRemote(server, remoteRoot, minSizeGb, run)
	if err != nil {
		return err
	}

	if dryRun {
		fmt.Printf("Found %d file(s) to process:\n\n", len(files))
		for i, f := range files {
			fmt.Printf("%d. %s\n", i+1, f.Path)
		}
		return nil
	}

	var failed []string

	for i, f := range files {
		logf("(%d/%d) Starting: %s", i+1, len(files), f.Path)

		if err := processFile(ctx, i+1, len(files), f, server, localStage, run, copier); err != nil {
			logf("(%d/%d) ERROR skipping %s: %v", i+1, len(files), filepath.Base(f.Path), err)
			failed = append(failed, f.Path)
			// Clean up any partial local files
			base := filepath.Join(localStage, filepath.Base(f.Path))
			os.Remove(base)
			os.Remove(strings.TrimSuffix(base, ".mkv") + "_h265.mkv")
		}
	}

	if len(failed) > 0 {
		logf("Completed with %d failure(s):", len(failed))
		for _, p := range failed {
			logf("  FAILED: %s", p)
		}
	} else {
		logf("All files processed successfully.")
	}
	return nil
}

func processFile(ctx context.Context, idx, total int, f RemoteFile, server, localStage string, run runner.Runner, copier copier.Copier) error {
	localInput, err := copier.CopyFrom(server, f.Path, localStage, nil)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}

	logf("(%d/%d) Copied locally: %s", idx, total, filepath.Base(localInput))

	localOutput := strings.TrimSuffix(localInput, ".mkv") + "_h265.mkv"

	logf("(%d/%d) Transcoding…", idx, total)
	if err := Transcode(ctx, localInput, localOutput, run, nil); err != nil {
		os.Remove(localInput)
		return fmt.Errorf("transcode failed: %w", err)
	}

	logf("(%d/%d) Transcode complete", idx, total)

	if err := copier.CopyTo(server, localOutput, filepath.Dir(f.Path), nil); err != nil {
		os.Remove(localInput)
		os.Remove(localOutput)
		return fmt.Errorf("upload failed: %w", err)
	}

	logf("(%d/%d) Uploaded result", idx, total)

	logf("(%d/%d) Removing original file from server", idx, total)
	sshBin := sshPath()
	rmCmd := run(sshBin, server, fmt.Sprintf("rm -f %q", f.Path))
	if err := rmCmd.Run(); err != nil {
		os.Remove(localInput)
		os.Remove(localOutput)
		return fmt.Errorf("failed to remove original: %w", err)
	}

	logf("(%d/%d) Removed original file from server", idx, total)

	os.Remove(localInput)
	os.Remove(localOutput)

	logf("(%d/%d) Finished: %s", idx, total, f.Path)
	return nil
}

func DiscoverRemote(server, root string, minSizeGb int64, run runner.Runner) ([]RemoteFile, error) {
	findArg := fmt.Sprintf(
		`find %q -type f -name '*.mkv' -size +%dG ! -name '*_h265.mkv' 2>/dev/null`,
		root,
		minSizeGb,
	)
	sshBin := sshPath()
	cmd := run(sshBin, server, findArg)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf(
			"discoverRemote failed: %w\noutput: %s",
			err,
			string(out),
		)
	}

	var files []RemoteFile
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		path := strings.TrimSpace(scanner.Text())

		if path == "" {
			continue
		}

		if !strings.HasPrefix(path, "/") {
			continue
		}

		files = append(files, RemoteFile{Path: path})
	}

	return files, scanner.Err()
}

// TranscodeProgress is one progress update from a running transcode.
type TranscodeProgress struct {
	Line    string // human-readable status line
	Percent float64
	FPS     float64
	AvgFPS  float64 // HandBrake only
	ETA     string  // e.g. 00h15m32s
}

// Transcode converts input to an H.265 1080p output. On Linux it uses ffmpeg
// with VAAPI so the whole pipeline runs on the GPU; elsewhere it uses
// HandBrakeCLI with the preset constant.
func Transcode(ctx context.Context, input, output string, run runner.Runner, progressFunc func(TranscodeProgress)) error {
	if runtime.GOOS == "linux" {
		return transcodeFFmpeg(ctx, input, output, run, progressFunc)
	}
	return transcodeHandBrake(ctx, input, output, progressFunc)
}

func transcodeHandBrake(ctx context.Context, input, output string, progressFunc func(TranscodeProgress)) error {
	cmd := exec.CommandContext(ctx,
		"HandBrakeCLI",
		"-i", input,
		"-o", output,
		"--preset", preset,
		// Keep the English track even when it is not first; fall back to any language.
		"--audio-lang-list", "eng,und",
		"--first-audio",
	)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	tracker := NewHandBrakeProgressTracker()
	done := make(chan struct{})
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(stdout)
		// HandBrake redraws its progress line with \r, so split on \r and \n.
		scanner.Split(func(data []byte, atEOF bool) (advance int, token []byte, err error) {
			if atEOF && len(data) == 0 {
				return 0, nil, nil
			}
			if i := indexOfByte(data, '\n'); i >= 0 {
				return i + 1, dropCRByte(data[0:i]), nil
			}
			if i := indexOfByte(data, '\r'); i >= 0 {
				if i+1 < len(data) && data[i+1] == '\n' {
					return i + 2, data[0:i], nil
				}
				return i + 1, data[0:i], nil
			}
			if atEOF {
				return len(data), dropCRByte(data), nil
			}
			return 0, nil, nil
		})

		for scanner.Scan() {
			line := scanner.Text()
			if progressFunc != nil {
				d := tracker.ParseProgressDetails(line)
				progressFunc(TranscodeProgress{Line: line, Percent: d.Percent, FPS: d.FPS, AvgFPS: d.AvgFPS, ETA: d.ETA})
			}
		}
	}()

	err = cmd.Wait()
	<-done

	if err != nil {
		_ = os.Remove(output)
		return err
	}

	return nil
}

// Helper to create the output filename from input
func MakeOutputPath(input string) string {
	return strings.TrimSuffix(input, ".mkv") + "_h265.mkv"
}

// RemoveOriginalFromServer removes the original file from the remote server
func RemoveOriginalFromServer(server, remotePath string, run runner.Runner) error {
	return run(sshPath(), server, fmt.Sprintf("rm -f -- %q", remotePath)).Run()
}

// sshPath returns the path to the system SSH binary, preferring Windows
// OpenSSH over Git Bash's MSYS2 ssh.exe which mangles Unix path arguments.
func sshPath() string {
	// Windows OpenSSH doesn't perform MSYS2 path conversion
	candidates := []string{
		`C:\Windows\System32\OpenSSH\ssh.exe`,
		`C:\Windows\SysWOW64\OpenSSH\ssh.exe`,
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "ssh"
}

func indexOfByte(data []byte, char byte) int {
	for i, b := range data {
		if b == char {
			return i
		}
	}
	return -1
}

func dropCRByte(data []byte) []byte {
	if len(data) > 0 && data[len(data)-1] == '\r' {
		return data[0 : len(data)-1]
	}
	return data
}
