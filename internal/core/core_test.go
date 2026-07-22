package core

import (
	"os/exec"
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
			wantArgs:   []string{sshPath(), "user@server", `rm -f -- "/media/file.mkv"`},
		},
		{
			name:       "path with spaces",
			server:     "user@server",
			remotePath: "/media/my file.mkv",
			wantArgs:   []string{sshPath(), "user@server", `rm -f -- "/media/my file.mkv"`},
		},
		{
			name:       "path with parentheses",
			server:     "user@server",
			remotePath: "/media/show (2020).mkv",
			wantArgs:   []string{sshPath(), "user@server", `rm -f -- "/media/show (2020).mkv"`},
		},
		{
			name:       "path with apostrophe",
			server:     "user@server",
			remotePath: "/media/A Knight's Tale.mkv",
			wantArgs:   []string{sshPath(), "user@server", `rm -f -- "/media/A Knight's Tale.mkv"`},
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
		})
	}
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

func TestDiscoverRemote_NoFiles(t *testing.T) {
	mockRunner := func(name string, args ...string) *exec.Cmd {
		// Return a command that outputs nothing
		cmd := exec.Command("true")
		return cmd
	}

	files, err := DiscoverRemote("server", "/media", 5, mockRunner)
	require.NoError(t, err)
	assert.Empty(t, files, "should find no files")
}

func TestDiscoverRemote_MultipleFiles(t *testing.T) {
	mockRunner := func(name string, args ...string) *exec.Cmd {
		// Create a command that outputs multiple file paths
		cmd := exec.Command("echo", "/media/file1.mkv\n/media/file2.mkv\n/media/dir/file3.mkv")
		return cmd
	}

	files, err := DiscoverRemote("server", "/media", 5, mockRunner)
	require.NoError(t, err)
	require.Len(t, files, 3, "should find 3 files")
	assert.Equal(t, "/media/file1.mkv", files[0].Path)
	assert.Equal(t, "/media/file2.mkv", files[1].Path)
	assert.Equal(t, "/media/dir/file3.mkv", files[2].Path)
}

func TestDiscoverRemote_IgnoresInvalidPaths(t *testing.T) {
	mockRunner := func(name string, args ...string) *exec.Cmd {
		// Output with some invalid paths (not starting with /)
		cmd := exec.Command("echo", "/media/valid.mkv\nrelative/path.mkv\n\n/another/valid.mkv")
		return cmd
	}

	files, err := DiscoverRemote("server", "/media", 5, mockRunner)
	require.NoError(t, err)
	require.Len(t, files, 2, "should only include valid absolute paths")
	assert.Equal(t, "/media/valid.mkv", files[0].Path)
	assert.Equal(t, "/another/valid.mkv", files[1].Path)
}
