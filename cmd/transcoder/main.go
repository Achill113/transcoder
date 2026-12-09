package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/Achill113/transcoder/internal/app"
	"github.com/Achill113/transcoder/internal/copier"
	"github.com/Achill113/transcoder/internal/core"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	server := flag.String("server", "", "SSH connection string (e.g. user@host)")
	path := flag.String("path", "", "Remote directory to scan for media files")
	stage := flag.String("stage", os.TempDir(), "Local staging directory")
	minGB := flag.Int64("min-gb", 5, "Minimum file size in GB to include")
	selectAll := flag.Bool("select-all", false, "Automatically select all discovered files without prompting")
	cli := flag.Bool("cli", false, "Run in headless CLI mode (no TUI)")
	dryRun := flag.Bool("dry-run", false, "List files that would be processed without transcoding (requires -cli)")
	flag.Parse()
	*stage = core.ExpandPath(*stage)

	runner := exec.Command
	cp, err := copier.SelectCopier(runner)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// Normalize paths that were passed with // prefix (Git Bash MSYS2 workaround)
	remotePath := strings.TrimPrefix(*path, "/")
	if !strings.HasPrefix(remotePath, "/") {
		remotePath = "/" + remotePath
	}

	if *cli {
		if *server == "" || *path == "" {
			fmt.Fprintln(os.Stderr, "-server and -path are required with -cli")
			os.Exit(1)
		}
		if err := core.Run(context.Background(), *server, remotePath, *stage, *minGB, *dryRun, runner, cp); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	var appModel tea.Model
	if *server != "" && *path != "" {
		appModel = app.NewWithConfig(runner, cp, *server, *path, *stage, *minGB, *selectAll)
	} else {
		appModel = app.New(runner, cp)
	}

	p := tea.NewProgram(appModel, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
