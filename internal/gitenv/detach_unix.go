//go:build unix

package gitenv

import (
	"os/exec"
	"syscall"
)

// detach starts cmd in a new session, which has no controlling terminal, so
// opening /dev/tty fails in it and in everything it spawns.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
