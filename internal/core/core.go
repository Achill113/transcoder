package core

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Achill113/transcoder/internal/copier"
	"github.com/Achill113/transcoder/internal/runner"
)

const defaultPreset = "H.265 VCN 1080p"

type RemoteFile struct {
	Path string
}

func getPreset() string {
	if preset := os.Getenv("PRESET"); preset != "" {
		return preset
	}
	return defaultPreset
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

	for i, f := range files {
		logf("(%d/%d) Starting: %s", i+1, len(files), f.Path)

		localInput, err := copier.CopyFrom(server, f.Path, localStage, nil)
		if err != nil {
			return err
		}

		logf("(%d/%d) Copied locally: %s", i+1, len(files), filepath.Base(localInput))

		localOutput := strings.TrimSuffix(localInput, ".mkv") + "_h265.mkv"

		logf("(%d/%d) Transcoding…", i+1, len(files))
		if err := Transcode(ctx, localInput, localOutput, run, nil); err != nil {
			return err
		}

		logf("(%d/%d) Transcode complete", i+1, len(files))

		if err := copier.CopyTo(server, localOutput, filepath.Dir(f.Path), nil); err != nil {
			return err
		}

		logf("(%d/%d) Uploaded result", i+1, len(files))

		// Remove the original file from the server
		logf("(%d/%d) Removing original file from server", i+1, len(files))
		if err := run("ssh", server, "sh", "-c", fmt.Sprintf("rm -f %q", f.Path)).Run(); err != nil {
			return fmt.Errorf("failed to remove original file %s: %w", f.Path, err)
		}

		logf("(%d/%d) Removed original file from server", i+1, len(files))

		if err := os.Remove(localInput); err != nil {
			return fmt.Errorf("failed to remove local input file %s: %w", localInput, err)
		}

		if err := os.Remove(localOutput); err != nil {
			return fmt.Errorf("failed to remove local output file %s: %w", localOutput, err)
		}

		logf("(%d/%d) Finished: %s", i+1, len(files), f.Path)
	}

	return nil
}

func DiscoverRemote(server, root string, minSizeGb int64, run runner.Runner) ([]RemoteFile, error) {
	cmd := run(
		"ssh",
		server,
		"sh", "-c",
		fmt.Sprintf(
			`set +H; exec find %q -type f -name '*.mkv' -size +%dG ! -name '*_h265.mkv'`,
			root,
			minSizeGb,
		),
	)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf(
			"discoverRemote failed: %w\n%s",
			err,
			out,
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

func Transcode(ctx context.Context, input, output string, run runner.Runner, progressFunc func(line string)) error {
	// Create command with context for cancellation support
	cmd := exec.CommandContext(ctx,
		"HandBrakeCLI",
		"-i", input,
		"-o", output,
		"--preset", getPreset(),
	)

	// Discard stdout but capture stderr for progress
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	// cmd.Stdout = io.Discard

	// Capture stderr to parse progress
	// stderr, err := cmd.StderrPipe()
	// if err != nil {
	// 	return fmt.Errorf("failed to create stderr pipe: %w", err)
	// }

	// Start the command
	if err := cmd.Start(); err != nil {
		return err
	}

	// Read stderr in a goroutine and send progress updates
	done := make(chan struct{})
	go func() {
		defer close(done)
		stdOutScanner := bufio.NewScanner(stdout)

		// Custom split function to handle both \n and \r
		stdOutScanner.Split(func(data []byte, atEOF bool) (advance int, token []byte, err error) {
			if atEOF && len(data) == 0 {
				return 0, nil, nil
			}
			// Look for \r or \n
			if i := indexOfByte(data, '\n'); i >= 0 {
				// Found newline
				return i + 1, dropCRByte(data[0:i]), nil
			}
			if i := indexOfByte(data, '\r'); i >= 0 {
				// Found carriage return
				// Check if next char is \n (CRLF)
				if i+1 < len(data) && data[i+1] == '\n' {
					return i + 2, data[0:i], nil
				}
				return i + 1, data[0:i], nil
			}
			// If at EOF, return what we have
			if atEOF {
				return len(data), dropCRByte(data), nil
			}
			// Request more data
			return 0, nil, nil
		})

		for stdOutScanner.Scan() {
			line := stdOutScanner.Text()
			if progressFunc != nil {
				progressFunc(line)
			}
		}

		// scanner := bufio.NewScanner(stderr)
		// // Custom split function to handle both \n and \r
		// scanner.Split(func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		// 	if atEOF && len(data) == 0 {
		// 		return 0, nil, nil
		// 	}
		// 	// Look for \r or \n
		// 	if i := indexOfByte(data, '\n'); i >= 0 {
		// 		// Found newline
		// 		return i + 1, dropCRByte(data[0:i]), nil
		// 	}
		// 	if i := indexOfByte(data, '\r'); i >= 0 {
		// 		// Found carriage return
		// 		// Check if next char is \n (CRLF)
		// 		if i+1 < len(data) && data[i+1] == '\n' {
		// 			return i + 2, data[0:i], nil
		// 		}
		// 		return i + 1, data[0:i], nil
		// 	}
		// 	// If at EOF, return what we have
		// 	if atEOF {
		// 		return len(data), dropCRByte(data), nil
		// 	}
		// 	// Request more data
		// 	return 0, nil, nil
		// })

		// for scanner.Scan() {
		// 	line := scanner.Text()
		// 	if progressFunc != nil {
		// 		progressFunc(line)
		// 	}
		// }
	}()

	// Wait for command to complete
	err = cmd.Wait()
	<-done // Wait for stderr reading to finish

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
	safePath := strings.ReplaceAll(remotePath, "(", `\(`)
	safePath = strings.ReplaceAll(safePath, ")", `\)`)
	safePath = strings.ReplaceAll(safePath, " ", `\ `)

	return run("ssh", server, "rm", "-f", "--", safePath).Run()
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
