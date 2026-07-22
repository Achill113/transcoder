package copier

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Achill113/transcoder/internal/runner"
)

func newScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	// Custom split function to handle both \n and \r
	scanner.Split(func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		if atEOF && len(data) == 0 {
			return 0, nil, nil
		}
		// Look for \r or \n
		if i := indexOf(data, '\n'); i >= 0 {
			// Found newline
			return i + 1, dropCR(data[0:i]), nil
		}
		if i := indexOf(data, '\r'); i >= 0 {
			// Found carriage return
			// Check if next char is \n (CRLF)
			if i+1 < len(data) && data[i+1] == '\n' {
				return i + 2, data[0:i], nil
			}
			return i + 1, data[0:i], nil
		}
		// If at EOF, return what we have
		if atEOF {
			return len(data), dropCR(data), nil
		}
		// Request more data
		return 0, nil, nil
	})
	return scanner
}

func indexOf(data []byte, char byte) int {
	for i, b := range data {
		if b == char {
			return i
		}
	}
	return -1
}

func dropCR(data []byte) []byte {
	if len(data) > 0 && data[len(data)-1] == '\r' {
		return data[0 : len(data)-1]
	}
	return data
}

// shellEscape escapes a string for safe use in a shell command.
// It wraps the string in single quotes and escapes any single quotes within.
func shellEscape(s string) string {
	// Replace each single quote with '\'' (close quote, escaped quote, open quote)
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

type Copier interface {
	CopyFrom(server, remotePath, localDir string, progressFunc func(line string)) (string, error)
	CopyTo(server, localFile, remoteDir string, progressFunc func(line string)) error
}

// windowsScpPath returns Windows OpenSSH's scp to avoid MSYS2 path mangling.
func windowsScpPath() string {
	candidates := []string{
		`C:\Windows\System32\OpenSSH\scp.exe`,
		`C:\Windows\SysWOW64\OpenSSH\scp.exe`,
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func SelectCopier(run runner.Runner) (Copier, error) {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("rsync"); err == nil {
			return RsyncCopier{Run: run}, nil
		}
	} else {
		// On Windows prefer the native OpenSSH scp to avoid MSYS2 path mangling
		if p := windowsScpPath(); p != "" {
			return ScpCopier{Run: run, Bin: p}, nil
		}
	}

	if _, err := exec.LookPath("scp"); err == nil {
		return ScpCopier{Run: run}, nil
	}

	return nil, fmt.Errorf("neither rsync nor scp found in PATH")
}

type RsyncCopier struct {
	Run runner.Runner
}

func (c RsyncCopier) CopyFrom(server, remotePath, localDir string, progressFunc func(line string)) (string, error) {
	cmd := c.Run(
		"rsync",
		"-a",
		"--info=progress2",
		server+":"+remotePath,
		localDir,
	)

	if progressFunc != nil {
		// Capture stdout and stderr to parse progress
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return "", fmt.Errorf("failed to create stdout pipe: %w", err)
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			return "", fmt.Errorf("failed to create stderr pipe: %w", err)
		}

		if err := cmd.Start(); err != nil {
			return "", err
		}

		// Read both pipes in goroutines
		done := make(chan struct{}, 2)
		readPipe := func(r io.Reader) {
			defer func() { done <- struct{}{} }()
			scanner := newScanner(r)
			for scanner.Scan() {
				progressFunc(scanner.Text())
			}
		}

		go readPipe(stdout)
		go readPipe(stderr)

		err = cmd.Wait()
		<-done
		<-done

		if err != nil {
			return "", err
		}
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			return "", err
		}
	}

	return filepath.Join(localDir, filepath.Base(remotePath)), nil
}

func (c RsyncCopier) CopyTo(server, localFile, remoteDir string, progressFunc func(line string)) error {
	// tmp := filepath.Base(localFile) + ".tmp"

	cmd := c.Run(
		"rsync",
		"-a",
		"--info=progress2",
		localFile,
		server+":"+remoteDir+"/"+filepath.Base(localFile),
	)

	if progressFunc != nil {
		// Capture stdout and stderr to parse progress
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return fmt.Errorf("failed to create stdout pipe: %w", err)
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			return fmt.Errorf("failed to create stderr pipe: %w", err)
		}

		if err := cmd.Start(); err != nil {
			return err
		}

		// Read both pipes in goroutines
		done := make(chan struct{}, 2)
		readPipe := func(r io.Reader) {
			defer func() { done <- struct{}{} }()
			scanner := newScanner(r)
			for scanner.Scan() {
				progressFunc(scanner.Text())
			}
		}

		go readPipe(stdout)
		go readPipe(stderr)

		err = cmd.Wait()
		<-done
		<-done

		if err != nil {
			return err
		}
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			return err
		}
	}

	return nil
}

type ScpCopier struct {
	Run runner.Runner
	Bin string // path to scp binary; defaults to "scp" if empty
}

func (c ScpCopier) bin() string {
	if c.Bin != "" {
		return c.Bin
	}
	return "scp"
}

func (c ScpCopier) CopyFrom(server, remotePath, localDir string, progressFunc func(line string)) (string, error) {
	cmd := c.Run(
		c.bin(),
		server+":"+remotePath,
		localDir,
	)

	if progressFunc != nil {
		// Capture stdout and stderr
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return "", fmt.Errorf("failed to create stdout pipe: %w", err)
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			return "", fmt.Errorf("failed to create stderr pipe: %w", err)
		}

		if err := cmd.Start(); err != nil {
			return "", err
		}

		// Read both pipes in goroutines
		done := make(chan struct{}, 2)
		readPipe := func(r io.Reader) {
			defer func() { done <- struct{}{} }()
			scanner := newScanner(r)
			for scanner.Scan() {
				progressFunc(scanner.Text())
			}
		}

		go readPipe(stdout)
		go readPipe(stderr)

		err = cmd.Wait()
		<-done
		<-done

		if err != nil {
			return "", err
		}
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			return "", err
		}
	}

	return filepath.Join(localDir, filepath.Base(remotePath)), nil
}

func (c ScpCopier) CopyTo(server, localFile, remoteDir string, progressFunc func(line string)) error {
	cmd := c.Run(
		c.bin(),
		localFile,
		server+":"+remoteDir+"/"+filepath.Base(localFile),
	)

	if progressFunc != nil {
		// Capture stdout and stderr
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return fmt.Errorf("failed to create stdout pipe: %w", err)
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			return fmt.Errorf("failed to create stderr pipe: %w", err)
		}

		if err := cmd.Start(); err != nil {
			return err
		}

		// Read both pipes in goroutines
		done := make(chan struct{}, 2)
		readPipe := func(r io.Reader) {
			defer func() { done <- struct{}{} }()
			scanner := newScanner(r)
			for scanner.Scan() {
				progressFunc(scanner.Text())
			}
		}

		go readPipe(stdout)
		go readPipe(stderr)

		err = cmd.Wait()
		<-done
		<-done

		if err != nil {
			return err
		}
	} else {
		if err := cmd.Run(); err != nil {
			return err
		}
	}

	return nil
}
