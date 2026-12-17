//go:build unix

package tunnel

import (
	"os/exec"
	"syscall"
)

// Some CLI installers use a shell shim that does not exec the real binary.
// Give each connector its own group so stopping it also ends its children.
func prepareProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func stopProcess(cmd *exec.Cmd) {
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		_ = cmd.Process.Kill()
	}
}
