package copier

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShellEscape(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "simple path",
			input:    "/path/to/file.mkv",
			expected: "'/path/to/file.mkv'",
		},
		{
			name:     "path with spaces",
			input:    "/path/to/The Office (US)/file.mkv",
			expected: "'/path/to/The Office (US)/file.mkv'",
		},
		{
			name:     "path with single quote",
			input:    "/path/to/file's.mkv",
			expected: "'/path/to/file'\\''s.mkv'",
		},
		{
			name:     "path with multiple single quotes",
			input:    "it's Bob's file's.mkv",
			expected: "'it'\\''s Bob'\\''s file'\\''s.mkv'",
		},
		{
			name:     "path with special chars",
			input:    "/path/with$dollar&ampersand.mkv",
			expected: "'/path/with$dollar&ampersand.mkv'",
		},
		{
			name:     "empty path",
			input:    "",
			expected: "''",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := shellEscape(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRsyncCopier_CopyTo_UsesShellCommand(t *testing.T) {
	// This test ensures RsyncCopier.CopyTo uses 'sh -c' for proper quoting
	// This was a bug that was fixed - we need to ensure it doesn't regress
	var sshCapturedArgs []string

	mockRunner := func(name string, args ...string) *exec.Cmd {
		if name == "ssh" {
			sshCapturedArgs = []string{name}
			sshCapturedArgs = append(sshCapturedArgs, args...)
		}
		return exec.Command("true")
	}

	copier := RsyncCopier{Run: mockRunner}
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test_h265.mkv")
	err := os.WriteFile(testFile, []byte("test"), 0644)
	require.NoError(t, err)

	err = copier.CopyTo("user@server", testFile, "/remote/path", nil)
	require.NoError(t, err)

	// Verify the ssh command (second call is the mv command)
	require.GreaterOrEqual(t, len(sshCapturedArgs), 4, "should have at least 4 arguments")
	assert.Equal(t, "ssh", sshCapturedArgs[0], "should use ssh")
	assert.Equal(t, "user@server", sshCapturedArgs[1], "should specify server")
	assert.Equal(t, "sh", sshCapturedArgs[2], "CRITICAL: should use sh for proper quoting")
	assert.Equal(t, "-c", sshCapturedArgs[3], "CRITICAL: should use -c flag for proper quoting")

	// Verify the mv command is properly quoted
	if len(sshCapturedArgs) > 4 {
		mvCmd := sshCapturedArgs[4]
		assert.True(t, strings.HasPrefix(mvCmd, "mv"), "should execute mv command")
		assert.Contains(t, mvCmd, `'`, "should use quotes for paths")
	}
}

func TestScpCopier_CopyTo_UsesShellCommand(t *testing.T) {
	// This test ensures ScpCopier.CopyTo uses 'sh -c' for proper quoting
	var sshCapturedArgs []string

	mockRunner := func(name string, args ...string) *exec.Cmd {
		if name == "ssh" {
			sshCapturedArgs = []string{name}
			sshCapturedArgs = append(sshCapturedArgs, args...)
		}
		return exec.Command("true")
	}

	copier := ScpCopier{Run: mockRunner}
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test_h265.mkv")
	err := os.WriteFile(testFile, []byte("test"), 0644)
	require.NoError(t, err)

	err = copier.CopyTo("user@server", testFile, "/remote/path", nil)
	require.NoError(t, err)

	// Verify the ssh command uses sh -c
	require.GreaterOrEqual(t, len(sshCapturedArgs), 4, "should have at least 4 arguments")
	assert.Equal(t, "ssh", sshCapturedArgs[0], "should use ssh")
	assert.Equal(t, "user@server", sshCapturedArgs[1], "should specify server")
	assert.Equal(t, "sh", sshCapturedArgs[2], "should use sh for proper quoting")
	assert.Equal(t, "-c", sshCapturedArgs[3], "should use -c flag for proper quoting")
}

func TestRsyncCopier_CopyTo_PathsWithSpaces(t *testing.T) {
	// Ensure paths with spaces are properly quoted
	var sshCapturedArgs []string

	mockRunner := func(name string, args ...string) *exec.Cmd {
		if name == "ssh" {
			sshCapturedArgs = []string{name}
			sshCapturedArgs = append(sshCapturedArgs, args...)
		}
		return exec.Command("true")
	}

	copier := RsyncCopier{Run: mockRunner}
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "my file_h265.mkv")
	err := os.WriteFile(testFile, []byte("test"), 0644)
	require.NoError(t, err)

	err = copier.CopyTo("user@server", testFile, "/remote/my path", nil)
	require.NoError(t, err)

	// The mv command should properly quote both paths
	if len(sshCapturedArgs) > 4 {
		mvCmd := sshCapturedArgs[4]
		assert.Contains(t, mvCmd, `'`, "should quote paths")
		// Should have format: mv '/remote/my path/my file_h265.mkv.tmp' '/remote/my path/my file_h265.mkv'
		assert.Contains(t, mvCmd, "my path", "should include path with spaces")
		assert.Contains(t, mvCmd, "my file_h265.mkv", "should include filename with spaces")
	}
}

func TestScpCopier_CopyTo_PathsWithSpaces(t *testing.T) {
	// Ensure paths with spaces are properly quoted
	var sshCapturedArgs []string

	mockRunner := func(name string, args ...string) *exec.Cmd {
		if name == "ssh" {
			sshCapturedArgs = []string{name}
			sshCapturedArgs = append(sshCapturedArgs, args...)
		}
		return exec.Command("true")
	}

	copier := ScpCopier{Run: mockRunner}
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "my file_h265.mkv")
	err := os.WriteFile(testFile, []byte("test"), 0644)
	require.NoError(t, err)

	err = copier.CopyTo("user@server", testFile, "/remote/my path", nil)
	require.NoError(t, err)

	// The mv command should properly quote both paths
	if len(sshCapturedArgs) > 4 {
		mvCmd := sshCapturedArgs[4]
		assert.Contains(t, mvCmd, `'`, "should quote paths")
		assert.Contains(t, mvCmd, "my path", "should include path with spaces")
		assert.Contains(t, mvCmd, "my file_h265.mkv", "should include filename with spaces")
	}
}

func TestRsyncCopier_CopyFrom(t *testing.T) {
	tmpDir := t.TempDir()
	var capturedArgs []string

	mockRunner := func(name string, args ...string) *exec.Cmd {
		capturedArgs = []string{name}
		capturedArgs = append(capturedArgs, args...)

		// Create the expected output file
		if name == "rsync" {
			dst := args[len(args)-1]
			_ = os.WriteFile(filepath.Join(dst, "movie.mkv"), []byte("data"), 0644)
		}

		return exec.Command("true")
	}

	copier := RsyncCopier{Run: mockRunner}
	localPath, err := copier.CopyFrom("user@server", "/remote/movie.mkv", tmpDir, nil)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(tmpDir, "movie.mkv"), localPath)
	assert.Equal(t, "rsync", capturedArgs[0])
}

func TestScpCopier_CopyFrom(t *testing.T) {
	tmpDir := t.TempDir()
	var capturedArgs []string

	mockRunner := func(name string, args ...string) *exec.Cmd {
		capturedArgs = []string{name}
		capturedArgs = append(capturedArgs, args...)

		// Create the expected output file
		if name == "scp" {
			dst := args[len(args)-1]
			_ = os.WriteFile(filepath.Join(dst, "movie.mkv"), []byte("data"), 0644)
		}

		return exec.Command("true")
	}

	copier := ScpCopier{Run: mockRunner}
	localPath, err := copier.CopyFrom("user@server", "/remote/movie.mkv", tmpDir, nil)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(tmpDir, "movie.mkv"), localPath)
	assert.Equal(t, "scp", capturedArgs[0])
}
