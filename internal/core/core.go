package core

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Achill113/transcoder/internal/copier"
	"github.com/Achill113/transcoder/internal/runner"
)

const preset = "H.265 VCN 1080p"

type RemoteFile struct {
	Path string
}

func logf(format string, args ...any) {
	ts := time.Now().Format("15:04:05")
	fmt.Printf("[%s] %s\n", ts, fmt.Sprintf(format, args...))
}

func Run(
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

		localInput, err := copier.CopyFrom(server, f.Path, localStage)
		if err != nil {
			return err
		}

		logf("(%d/%d) Copied locally: %s", i+1, len(files), filepath.Base(localInput))

		localOutput := strings.TrimSuffix(localInput, ".mkv") + "_h265.mkv"

		logf("(%d/%d) Transcoding…", i+1, len(files))
		if err := Transcode(localInput, localOutput, run); err != nil {
			return err
		}

		logf("(%d/%d) Transcode complete", i+1, len(files))

		if err := copier.CopyTo(server, localOutput, filepath.Dir(f.Path)); err != nil {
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
			logf("Skipping non-path output: %q", path)
			continue
		}

		files = append(files, RemoteFile{Path: path})
	}

	return files, scanner.Err()
}

func Transcode(input, output string, run runner.Runner) error {
	cmd := run(
		"HandBrakeCLI",
		"-i", input,
		"-o", output,
		"--preset", preset,
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	logf("HandBrake started for %s", filepath.Base(input))

	if err := cmd.Run(); err != nil {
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
	return run("ssh", server, "sh", "-c", fmt.Sprintf("rm -f %q", remotePath)).Run()
}
