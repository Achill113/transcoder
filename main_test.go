package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fakeCommand(success bool) CommandRunner {
	return func(name string, args ...string) *exec.Cmd {
		cs := []string{"-test.run=TestHelperProcess", "--", name}
		cs = append(cs, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = append(os.Environ(),
			"GO_WANT_HELPER_PROCESS=1",
			func() string {
				if success {
					return "EXIT_CODE=0"
				}
				return "EXIT_CODE=1"
			}(),
		)
		return cmd
	}
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	code := os.Getenv("EXIT_CODE")
	if code != "0" {
		os.Exit(1)
	}
	os.Exit(0)
}

func createFile(t *testing.T, path string, size int64) {
	t.Helper()
	f, err := os.Create(path)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(size))
	require.NoError(t, f.Close())
}

func TestSuccessfulTranscodeDeletesOriginal(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "movie.mkv")

	createFile(t, input, 6*1024*1024*1024)

	err := Run(dir, 5, fakeCommand(true))
	require.NoError(t, err)

	_, err = os.Stat(input)
	assert.True(t, os.IsNotExist(err))

	_, err = os.Stat(filepath.Join(dir, "movie_h265.mkv"))
	assert.NoError(t, err)
}

func TestFailureDoesNotDeleteOriginal(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "fail.mkv")

	createFile(t, input, 6*1024*1024*1024)

	err := Run(dir, 5, fakeCommand(false))
	assert.Error(t, err)

	_, err = os.Stat(input)
	assert.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, "fail_h265.mkv"))
	assert.True(t, os.IsNotExist(err))
}

func TestSkipsAlreadyConverted(t *testing.T) {
	dir := t.TempDir()

	orig := filepath.Join(dir, "done.mkv")
	out := filepath.Join(dir, "done_h265.mkv")

	createFile(t, orig, 6*1024*1024*1024)
	createFile(t, out, 1)

	err := Run(dir, 5, fakeCommand(true))
	require.NoError(t, err)

	_, err = os.Stat(orig)
	assert.NoError(t, err)
}

func TestSkipsSmallFiles(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "small.mkv")

	createFile(t, small, 1*1024*1024)

	err := Run(dir, 5, fakeCommand(true))
	require.NoError(t, err)

	_, err = os.Stat(small)
	assert.NoError(t, err)
}
