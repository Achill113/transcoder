package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const preset = "H.265 VCN 1080p"

// CommandRunner allows mocking exec.Command in tests
type CommandRunner func(name string, args ...string) *exec.Cmd

func main() {
	inputDir := flag.String("input", "", "Input directory")
	minSizeGb := flag.Int64("min-size-gb", 5, "Minimum file size in GB")
	flag.Parse()

	if *inputDir == "" {
		fmt.Fprintln(os.Stderr, "input directory is required")
		os.Exit(1)
	}

	err := Run(*inputDir, *minSizeGb, exec.Command)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func Run(inputDir string, minSizeGb int64, runCmd CommandRunner) error {
	info, err := os.Stat(inputDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("directory '%s' does not exist", inputDir)
	}

	if _, err := exec.LookPath("HandBrakeCLI"); err != nil {
		return errors.New("HandBrakeCLI not found in PATH")
	}

	minBytes := minSizeGb * 1024 * 1024 * 1024

	return filepath.WalkDir(inputDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		if !strings.HasSuffix(strings.ToLower(d.Name()), ".mkv") {
			return nil
		}

		if strings.HasSuffix(strings.TrimSuffix(d.Name(), ".mkv"), "_h265") {
			return nil
		}

		info, err := d.Info()
		if err != nil || info.Size() <= minBytes {
			return nil
		}

		output := strings.TrimSuffix(path, ".mkv") + "_h265.mkv"

		if _, err := os.Stat(output); err == nil {
			fmt.Println("Skipping:", path)
			return nil
		}

		fmt.Println("Processing:", path)

		cmd := runCmd(
			"HandBrakeCLI",
			"-i", path,
			"-o", output,
			"--preset", preset,
		)

		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			_ = os.Remove(output)
			return fmt.Errorf("failed processing %s: %w", path, err)
		}

		return os.Remove(path)
	})
}
