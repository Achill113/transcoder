package core

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoveOriginalFromServer(t *testing.T) {
	tests := []struct {
		name       string
		server     string
		remotePath string
		wantArgs   []string
	}{
		{
			name:       "simple path",
			server:     "user@server",
			remotePath: "/media/file.mkv",
			wantArgs:   []string{"ssh", "user@server", "sh", "-c", `rm -f "/media/file.mkv"`},
		},
		{
			name:       "path with spaces",
			server:     "user@server",
			remotePath: "/media/my file.mkv",
			wantArgs:   []string{"ssh", "user@server", "sh", "-c", `rm -f "/media/my file.mkv"`},
		},
		{
			name:       "path with special characters",
			server:     "user@server",
			remotePath: "/media/file's movie.mkv",
			wantArgs:   []string{"ssh", "user@server", "sh", "-c", `rm -f "/media/file's movie.mkv"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedArgs []string
			mockRunner := func(name string, args ...string) *exec.Cmd {
				capturedArgs = []string{name}
				capturedArgs = append(capturedArgs, args...)
				// Return a valid but no-op command
				return exec.Command("true")
			}

			err := RemoveOriginalFromServer(tt.server, tt.remotePath, mockRunner)
			require.NoError(t, err)

			assert.Equal(t, tt.wantArgs, capturedArgs, "command args should match expected")

			// Verify that sh -c is used
			assert.Contains(t, capturedArgs, "sh", "should use sh")
			assert.Contains(t, capturedArgs, "-c", "should use -c flag")
		})
	}
}

func TestRemoveOriginalFromServer_UsesShellCommand(t *testing.T) {
	// This test ensures we're using 'sh -c' which is critical for proper quoting
	var capturedArgs []string
	mockRunner := func(name string, args ...string) *exec.Cmd {
		capturedArgs = []string{name}
		capturedArgs = append(capturedArgs, args...)
		return exec.Command("true")
	}

	_ = RemoveOriginalFromServer("server", "/path/to/file.mkv", mockRunner)

	// Verify the command structure
	require.GreaterOrEqual(t, len(capturedArgs), 5, "should have at least 5 arguments")
	assert.Equal(t, "ssh", capturedArgs[0], "should use ssh")
	assert.Equal(t, "server", capturedArgs[1], "should specify server")
	assert.Equal(t, "sh", capturedArgs[2], "should use sh")
	assert.Equal(t, "-c", capturedArgs[3], "should use -c flag")
	assert.True(t, strings.HasPrefix(capturedArgs[4], "rm -f"), "should execute rm -f command")
}

func TestMakeOutputPath(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"/path/to/file.mkv", "/path/to/file_h265.mkv"},
		{"/another/path/movie.mkv", "/another/path/movie_h265.mkv"},
		{"file.mkv", "file_h265.mkv"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := MakeOutputPath(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}
