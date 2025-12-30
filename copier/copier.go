package copier

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/Achill113/transcoder/runner"
)

type Copier interface {
	CopyFrom(server, remotePath, localDir string) (string, error)
	CopyTo(server, localFile, remoteDir string) error
}

func SelectCopier(run runner.Runner) (Copier, error) {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("rsync"); err == nil {
			return RsyncCopier{run: run}, nil
		}
	}

	if _, err := exec.LookPath("scp"); err == nil {
		return ScpCopier{run: run}, nil
	}

	return nil, fmt.Errorf("neither rsync nor scp found in PATH")
}

type RsyncCopier struct {
	run runner.Runner
}

func (c RsyncCopier) CopyFrom(server, remotePath, localDir string) (string, error) {
	cmd := c.run(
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

	if err := c.run(
		"rsync",
		"-a",
		localFile,
		server+":"+remoteDir+"/"+tmp,
	).Run(); err != nil {
		return err
	}

	return c.run(
		"ssh",
		server,
		fmt.Sprintf("mv %s/%s %s/%s",
			remoteDir,
			tmp,
			remoteDir,
			filepath.Base(localFile),
		),
	).Run()
}

type ScpCopier struct {
	run runner.Runner
}

func (c ScpCopier) CopyFrom(server, remotePath, localDir string) (string, error) {
	cmd := c.run(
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

	if err := c.run(
		"scp",
		localFile,
		server+":"+remoteDir+"/"+tmp,
	).Run(); err != nil {
		return err
	}

	return c.run(
		"ssh",
		server,
		fmt.Sprintf("mv %s/%s %s/%s",
			remoteDir,
			tmp,
			remoteDir,
			filepath.Base(localFile),
		),
	).Run()
}
