package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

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
		// Args format: ... "ssh" server "sh" "-c" "command"
		if len(args) > 7 && args[5] == "sh" && args[6] == "-c" {
			// Check what command is being run
			cmd := args[7]
			if len(cmd) >= 2 && cmd[:2] == "rm" {
				// rm command - just succeed
			} else {
				// find command - output file list
				_, _ = os.Stdout.WriteString("/media/movie.mkv\n")
			}
		} else {
			// Old format or unknown - output file list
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

func TestDiscoverRemote_CommandFormat(t *testing.T) {
	var capturedArgs []string
	mockRunner := func(name string, args ...string) *exec.Cmd {
		capturedArgs = []string{name}
		capturedArgs = append(capturedArgs, args...)
		return exec.Command("echo", "/media/test.mkv")
	}

	_, _ = core.DiscoverRemote("user@server", "/media", 5, mockRunner)

	// Verify command format
	require.GreaterOrEqual(t, len(capturedArgs), 4)
	assert.Equal(t, "ssh", capturedArgs[0])
	assert.Equal(t, "user@server", capturedArgs[1])
	assert.Equal(t, "sh", capturedArgs[2])
	assert.Equal(t, "-c", capturedArgs[3])
}
