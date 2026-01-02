package runner

import "os/exec"

type Runner func(name string, args ...string) *exec.Cmd
