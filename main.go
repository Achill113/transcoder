package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Achill113/transcoder/copier"
	"github.com/Achill113/transcoder/runner"
)

const preset = "H.265 VCN 1080p"

type RemoteFile struct {
	Path string
}

func main() {
	server := flag.String("server", "", "user@host")
	remotePath := flag.String("path", "", "remote media root path")
	localStage := flag.String("stage", os.TempDir(), "local staging directory")
	minSizeGb := flag.Int64("min-size-gb", 5, "minimum size in GB")
	dryRun := flag.Bool("dry-run", false, "only discover and list files without processing")
	flag.Parse()

	if *server == "" || *remotePath == "" {
		fmt.Fprintln(os.Stderr, "--server and --path are required")
		os.Exit(1)
	}

	runner := exec.Command
	cp, err := copier.SelectCopier(runner)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := Run(*server, *remotePath, *localStage, *minSizeGb, *dryRun, runner, cp); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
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
	files, err := discoverRemote(server, remoteRoot, minSizeGb, run)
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
		if err := transcode(localInput, localOutput, run); err != nil {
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

		_ = os.Remove(localInput)
		_ = os.Remove(localOutput)

		logf("(%d/%d) Finished: %s", i+1, len(files), f.Path)
	}

	return nil
}

/* ---------------- core operations ---------------- */

func discoverRemote(server, root string, minSizeGb int64, run runner.Runner) ([]RemoteFile, error) {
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

func transcode(input, output string, run runner.Runner) error {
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
