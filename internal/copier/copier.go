package copier

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/Achill113/transcoder/internal/runner"
)

type Copier interface {
	CopyFrom(server, remotePath, localDir string) (string, error)
	CopyTo(server, localFile, remoteDir string) error
}

func SelectCopier(run runner.Runner) (Copier, error) {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("rsync"); err == nil {
			return RsyncCopier{Run: run}, nil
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

func (c RsyncCopier) CopyFrom(server, remotePath, localDir string) (string, error) {
	cmd := c.Run(
		"rsync",
		"-a",
		"--info=progress2",
		server+":"+remotePath,
		localDir,
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return "", err
	}

	return filepath.Join(localDir, filepath.Base(remotePath)), nil
}

func (c RsyncCopier) CopyTo(server, localFile, remoteDir string) error {
	tmp := filepath.Base(localFile) + ".tmp"

	if err := c.Run(
		"rsync",
		"-a",
		localFile,
		server+":"+remoteDir+"/"+tmp,
	).Run(); err != nil {
		return err
	}

	return c.Run(
		"ssh",
		server,
		"sh", "-c",
		fmt.Sprintf("mv %q %q",
			remoteDir+"/"+tmp,
			remoteDir+"/"+filepath.Base(localFile),
		),
	).Run()
}

type ScpCopier struct {
	Run runner.Runner
}

func (c ScpCopier) CopyFrom(server, remotePath, localDir string) (string, error) {
	cmd := c.Run(
		"scp",
		server+":"+remotePath,
		localDir,
	)

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return "", err
	}

	return filepath.Join(localDir, filepath.Base(remotePath)), nil
}

func (c ScpCopier) CopyTo(server, localFile, remoteDir string) error {
	tmp := filepath.Base(localFile) + ".tmp"

	if err := c.Run(
		"scp",
		localFile,
		server+":"+remoteDir+"/"+tmp,
	).Run(); err != nil {
		return err
	}

	return c.Run(
		"ssh",
		server,
		"sh", "-c",
		fmt.Sprintf("mv %q %q",
			remoteDir+"/"+tmp,
			remoteDir+"/"+filepath.Base(localFile),
		),
	).Run()
}
