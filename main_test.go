package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

/* -------- fake command runner -------- */

func fakeRunner(t *testing.T) Runner {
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
		// fake discovery output
		_, _ = os.Stdout.WriteString("/media/movie.mkv|6442450944\n")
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

	err := Run(
		"user@server",
		"/media",
		stage,
		5,
		fakeRunner(t),
	)

	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(stage, "movie.mkv"))
	assert.True(t, os.IsNotExist(err))
}

func TestDiscoverRemote(t *testing.T) {
	files, err := discoverRemote(
		"user@server",
		"/media",
		5,
		fakeRunner(t),
	)

	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "/media/movie.mkv", files[0].Path)
}
