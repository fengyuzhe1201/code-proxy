//go:build !unix

package tunnel

import "os/exec"

func prepareProcess(cmd *exec.Cmd) {}
func stopProcess(cmd *exec.Cmd)    { _ = cmd.Process.Kill() }
