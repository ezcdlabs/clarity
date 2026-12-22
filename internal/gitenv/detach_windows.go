package gitenv

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW, which package syscall does not define.
const createNoWindow = 0x08000000

// detach gives cmd an invisible console of its own instead of clarity's, so
// nothing it spawns can prompt on the TUI's screen.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}
