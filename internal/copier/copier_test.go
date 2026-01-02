package copier

import (
	"os"
	"os/exec"
	"path/filepath"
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

func TestRsyncCopier_CopyTo(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.mkv")
	err := os.WriteFile(testFile, []byte("test content"), 0644)
	require.NoError(t, err)

	var capturedArgs []string
	mockRunner := func(name string, args ...string) *exec.Cmd {
		capturedArgs = []string{name}
		capturedArgs = append(capturedArgs, args...)
		return exec.Command("true")
	}

	copier := RsyncCopier{Run: mockRunner}
	err = copier.CopyTo("user@server", testFile, "/remote/path", nil)

	require.NoError(t, err)
	assert.Equal(t, "rsync", capturedArgs[0])
	assert.Contains(t, capturedArgs, "user@server:/remote/path/test.mkv")
}

func TestScpCopier_CopyTo(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.mkv")
	err := os.WriteFile(testFile, []byte("test content"), 0644)
	require.NoError(t, err)

	var capturedArgs []string
	mockRunner := func(name string, args ...string) *exec.Cmd {
		capturedArgs = []string{name}
		capturedArgs = append(capturedArgs, args...)
		return exec.Command("true")
	}

	copier := ScpCopier{Run: mockRunner}
	err = copier.CopyTo("user@server", testFile, "/remote/path", nil)

	require.NoError(t, err)
	assert.Equal(t, "scp", capturedArgs[0])
	assert.Contains(t, capturedArgs, "user@server:/remote/path/test.mkv")
}

func TestRsyncCopier_CopyFrom_WithProgress(t *testing.T) {
	tmpDir := t.TempDir()

	mockRunner := func(name string, args ...string) *exec.Cmd {
		// Create the expected output file
		if name == "rsync" {
			dst := args[len(args)-1]
			_ = os.WriteFile(filepath.Join(dst, "movie.mkv"), []byte("data"), 0644)
		}
		return exec.Command("true")
	}

	copier := RsyncCopier{Run: mockRunner}
	_, err := copier.CopyFrom("user@server", "/remote/movie.mkv", tmpDir, func(line string) {
		// Progress callback
	})

	require.NoError(t, err)
	// This just tests that the function doesn't panic with a callback
}

func TestScpCopier_CopyFrom_WithProgress(t *testing.T) {
	tmpDir := t.TempDir()

	mockRunner := func(name string, args ...string) *exec.Cmd {
		// Create the expected output file
		if name == "scp" {
			dst := args[len(args)-1]
			_ = os.WriteFile(filepath.Join(dst, "movie.mkv"), []byte("data"), 0644)
		}
		return exec.Command("true")
	}

	copier := ScpCopier{Run: mockRunner}
	_, err := copier.CopyFrom("user@server", "/remote/movie.mkv", tmpDir, func(line string) {
		// Progress callback
	})

	require.NoError(t, err)
}
