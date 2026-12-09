package core

import (
	"os"
	"path/filepath"
	"strings"
)

// ExpandPath expands a leading "~" (or "~/", "~\") to the user's home directory.
// Shells normally do this, but not for quoted values, "-stage=~/x" in some
// shells, or text typed into the TUI.
func ExpandPath(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, p[1:])
}
