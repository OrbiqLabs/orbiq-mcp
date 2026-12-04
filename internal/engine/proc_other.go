//go:build !windows

package engine

import (
	"os/exec"
	"syscall"
)

func hideWindow(cmd *exec.Cmd) {
	// Own process group so terminal signals aimed at the daemon do not hit the engine twice.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
