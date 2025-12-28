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
)

const preset = "H.265 VCN 1080p"

// Runner abstracts exec.Command for testing
type Runner func(name string, args ...string) *exec.Cmd

type RemoteFile struct {
	Path string
}

func main() {
	server := flag.String("server", "", "user@host")
	remotePath := flag.String("path", "", "remote media root path")
	localStage := flag.String("stage", os.TempDir(), "local staging directory")
	minSizeGb := flag.Int64("min-size-gb", 5, "minimum size in GB")
	flag.Parse()

	if *server == "" || *remotePath == "" {
		fmt.Fprintln(os.Stderr, "--server and --path are required")
		os.Exit(1)
	}

	if err := Run(*server, *remotePath, *localStage, *minSizeGb, exec.Command); err != nil {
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
	run Runner,
) error {
	files, err := discoverRemote(server, remoteRoot, minSizeGb, run)
	if err != nil {
		return err
	}

	for i, f := range files {
		logf("(%d/%d) Starting: %s", i+1, len(files), f.Path)

		localInput, err := rsyncFrom(server, f.Path, localStage, run)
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

		if err := rsyncTo(server, localOutput, filepath.Dir(f.Path), run); err != nil {
			return err
		}

		logf("(%d/%d) Uploaded result", i+1, len(files))

		_ = os.Remove(localInput)
		_ = os.Remove(localOutput)

		logf("(%d/%d) Finished: %s", i+1, len(files), f.Path)
	}

	return nil
}

/* ---------------- core operations ---------------- */

func discoverRemote(server, root string, minSizeGb int64, run Runner) ([]RemoteFile, error) {
	cmd := run(
		"ssh",
		server,
		"sh", "-c",
		fmt.Sprintf(
			`set +H; find %q -type f -name '*.mkv' -size +%dG ! -name '*_h265.mkv'`,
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
		files = append(files, RemoteFile{Path: path})
	}

	return files, scanner.Err()
}

func rsyncFrom(server, remotePath, localDir string, run Runner) (string, error) {
	cmd := run(
		"rsync",
		"-a",
		server+":"+remotePath,
		localDir,
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return "", err
	}

	return filepath.Join(localDir, filepath.Base(remotePath)), nil
}

func transcode(input, output string, run Runner) error {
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

func rsyncTo(server, localFile, remoteDir string, run Runner) error {
	tmp := filepath.Base(localFile) + ".tmp"

	if err := run(
		"rsync",
		"-a",
		localFile,
		server+":"+remoteDir+"/"+tmp,
	).Run(); err != nil {
		return err
	}

	return run(
		"ssh",
		server,
		fmt.Sprintf("mv %s/%s %s/%s",
			remoteDir,
			tmp,
			remoteDir,
			filepath.Base(localFile),
		),
	).Run()
}
