package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Achill113/transcoder/internal/core"
	"github.com/Achill113/transcoder/internal/runner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isSSHBinary reports whether name refers to an ssh executable, regardless
// of whether it's the bare "ssh" or an absolute path to ssh.exe (sshPath()
// resolves to the latter on machines with Windows OpenSSH installed).
func isSSHBinary(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	return base == "ssh" || base == "ssh.exe"
}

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
	switch {
	case isSSHBinary(args[3]):
		// Args format: ... <ssh> server "<command>"
		if len(args) > 5 && len(args[5]) >= 2 && args[5][:2] == "rm" {
			// rm command - just succeed
		} else {
			// find command - output file list
			_, _ = os.Stdout.WriteString("/media/movie.mkv\n")
		}
	case args[3] == "rsync":
		// create local staged file
		dst := args[len(args)-1]
		_ = os.WriteFile(filepath.Join(dst, "movie.mkv"), []byte("data"), 0644)
	case args[3] == "HandBrakeCLI":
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

	// Verify command format: ssh <server> <single find command string>
	require.Len(t, capturedArgs, 3)
	assert.True(t, isSSHBinary(capturedArgs[0]), "expected an ssh binary, got %q", capturedArgs[0])
	assert.Equal(t, "user@server", capturedArgs[1])
	assert.Contains(t, capturedArgs[2], `find "/media"`)
	assert.Contains(t, capturedArgs[2], "-size +5G")
}
