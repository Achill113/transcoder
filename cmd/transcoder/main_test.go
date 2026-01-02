package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Achill113/transcoder/internal/copier"
	"github.com/Achill113/transcoder/internal/core"
	"github.com/Achill113/transcoder/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

/* -------- fake command runner -------- */

func fakeRunner(t *testing.T) runner.Runner {
	return func(name string, args ...string) *exec.Cmd {
		cs := []string{"-test.run=TestHelperProcess", "--", name}
		cs = append(cs, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = append(os.Environ(),
			"GO_WANT_HELPER_PROCESS=1",
		)
		return cmd
	}
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}

	args := os.Args
	switch args[3] {
	case "ssh":
		// Check if it's the rm command (removing original file)
		if len(args) > 4 && args[4] == "rm" {
			// do nothing, just succeed
		} else {
			// fake discovery output (find command)
			_, _ = os.Stdout.WriteString("/media/movie.mkv\n")
		}
	case "rsync":
		// create local staged file
		dst := args[len(args)-1]
		_ = os.WriteFile(filepath.Join(dst, "movie.mkv"), []byte("data"), 0644)
	case "HandBrakeCLI":
		out := args[argsLen(args, "-o")+1]
		_ = os.WriteFile(out, []byte("encoded"), 0644)
	}

	os.Exit(0)
}

func argsLen(args []string, key string) int {
	for i := range args {
		if args[i] == key {
			return i
		}
	}
	return -1
}

/* ---------------- tests ---------------- */

func TestFullPipeline(t *testing.T) {
	stage := t.TempDir()

	run := fakeRunner(t)
	cp := copier.RsyncCopier{Run: run}

	err := core.Run(
		context.Background(),
		"user@server",
		"/media",
		stage,
		5,
		false,
		run,
		cp,
	)

	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(stage, "movie.mkv"))
	assert.True(t, os.IsNotExist(err))
}

func TestDiscoverRemote(t *testing.T) {
	files, err := core.DiscoverRemote(
		"user@server",
		"/media",
		5,
		fakeRunner(t),
	)

	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "/media/movie.mkv", files[0].Path)
}

func TestRemoteFileRemoval(t *testing.T) {
	// Track SSH commands to verify rm is called
	var sshCommands [][]string

	runnerWithTracking := func(name string, args ...string) *exec.Cmd {
		if name == "ssh" {
			sshCommands = append(sshCommands, args)
		}

		// Use the standard helper process
		cs := []string{"-test.run=TestHelperProcess", "--", name}
		cs = append(cs, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS=1")
		return cmd
	}

	stage := t.TempDir()
	cp := copier.RsyncCopier{Run: runnerWithTracking}

	err := core.Run(context.Background(), "user@server", "/media", stage, 5, false, runnerWithTracking, cp)
	require.NoError(t, err)

	// Verify that a remote removal command was executed
	foundRemoval := false
	for _, args := range sshCommands {
		// Look for: sh -c "rm -f ..."
		if len(args) >= 4 && args[1] == "sh" && args[2] == "-c" {
			if len(args) > 3 && (args[3] == "rm" || (len(args[3]) >= 2 && args[3][:2] == "rm")) {
				foundRemoval = true
				// Verify it uses sh -c
				assert.Equal(t, "sh", args[1], "should use sh")
				assert.Equal(t, "-c", args[2], "should use -c")
				break
			}
		}
	}

	assert.True(t, foundRemoval, "should execute remote file removal command with sh -c")
}

func TestLocalFileRemoval(t *testing.T) {
	stage := t.TempDir()
	run := fakeRunner(t)
	cp := copier.RsyncCopier{Run: run}

	err := core.Run(context.Background(), "user@server", "/media", stage, 5, false, run, cp)
	require.NoError(t, err)

	// Verify local files are removed after processing
	files, err := os.ReadDir(stage)
	require.NoError(t, err)

	// Directory should be empty (both input and output files removed)
	assert.Empty(t, files, "local files should be removed after processing")
}
