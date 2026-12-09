# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A Go TUI (Bubble Tea) application that discovers large `.mkv` files on a remote SSH server, downloads them, transcodes them to H.265 via `HandBrakeCLI`, uploads the result back, and deletes the original. It also has a headless `-cli` mode for scripting.

## Commands

```bash
go build -o transcoder ./cmd/transcoder   # build
go test ./...                             # run all tests
go test -race -coverprofile=coverage.txt -covermode=atomic ./...   # matches CI
go test ./internal/core/... -run TestDiscoverRemote_MultipleFiles -v   # single test
golangci-lint run                         # lint (installed locally; no repo config file)
```

CI (`.github/workflows/ci.yml`) runs `go test -v ./...`, then a coverage run, then cross-compiles for linux/windows/darwin (amd64+arm64) on tags, and publishes a GitHub release for `v*` tags.

Requires Go 1.24+, `HandBrakeCLI` on PATH, SSH access to the target server, and `rsync` (or `scp` fallback).

## Architecture

**Package flow:** `cmd/transcoder` (CLI entry) → `internal/app` (Bubble Tea TUI, screen state machine) → `internal/core` (transcode/discover/orchestration logic, `core.Run`) → `internal/copier` and `internal/runner` (external process abstractions).

**Dependency injection via `runner.Runner`:** Almost every piece of remote/external-process logic (`core.DiscoverRemote`, `core.Transcode`, `copier.RsyncCopier`, `copier.ScpCopier`, SSH `rm` calls) takes a `runner.Runner` — a `func(name string, args ...string) *exec.Cmd` — instead of calling `exec.Command` directly. Production code passes `exec.Command`; tests pass a fake that re-execs the test binary with `-test.run=TestHelperProcess` (see `fakeRunner` in `cmd/transcoder/main_test.go` and equivalents in `internal/core/core_test.go`, `internal/copier/copier_test.go`) to simulate subprocess behavior without touching a real network or shelling out for real. When adding new code that shells out, thread the `runner.Runner` through rather than calling `exec.Command` inline, so it stays testable.

**`copier.Copier` interface:** abstracts file transfer (`CopyFrom`/`CopyTo`) over `RsyncCopier` and `ScpCopier`. `copier.SelectCopier` picks rsync when available (preferred, has resumable progress via `--info=progress2`), falling back to scp, with Windows-specific handling (prefers native Windows OpenSSH `scp.exe`/`ssh.exe` over Git Bash's MSYS2 build, which mangles Unix-style path arguments — see `sshPath()` in `internal/core/core.go` and `windowsScpPath()` in `internal/copier/copier.go`).

**Two execution modes from `cmd/transcoder/main.go`:**
- TUI mode (default): drives `internal/app.Model`, a Bubble Tea state machine with four screens (`ScreenConfig` → `ScreenDiscovery` → `ScreenSelection` → `ScreenProcessing`), each screen having its own sub-model/`Update`/`View` in its own file (`config.go`, `discovery.go`, `selection.go`, `processing.go`). Screen transitions happen via typed messages defined in `messages.go` (`ConfigCompleteMsg` → `FilesDiscoveredMsg` → `SelectionCompleteMsg` → `AllFilesProcessedMsg`). If `-server`/`-path` flags are given, the TUI skips straight to `ScreenDiscovery` (`app.NewWithConfig`); `-select-all` additionally skips the selection screen.
- Headless CLI mode (`-cli`): calls `core.Run` directly, which does discovery → per-file (download → transcode → upload → remove-original) synchronously, logging to stdout. Supports `-dry-run` to only list matched files.

**Processing model concurrency:** `ProcessingModel.processFile` (in `internal/app/processing.go`) runs the download/transcode/upload/cleanup pipeline for one file in a goroutine, streaming progress back to the Bubble Tea event loop over a `chan tea.Msg`, with a self-perpetuating `listenForMessages` `tea.Cmd` that re-arms itself after each message (the `ContinueCmd` field pattern on `PhaseChangeMsg`/`CopyProgressMsg`/`TranscodeProgressMsg`). Progress percentages/FPS/ETA are parsed from HandBrake and rsync's stdout by `internal/app/progress.go`.

**Path normalization:** `main.go` strips/re-adds a leading `/` on `-path` to work around a Git Bash/MSYS2 quirk where paths starting with `/` get expanded as if they were Windows paths.

**HandBrake preset:** hardcoded to `"H.265 VCN 1080p"` as the `preset` constant in `internal/core/core.go` — this is the one place to change if the target encode profile changes.
