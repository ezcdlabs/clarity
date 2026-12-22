package gitenv

import (
	"os/exec"
	"sync/atomic"
)

var detached atomic.Bool

// SetDetached decides whether commands prepared by Apply are cut off from the
// terminal clarity runs in. The TUI turns it on before its first git call;
// everything else leaves it off, because report, check and plain mode own no
// screen and a passphrase prompt there is legitimate.
//
// GIT_TERMINAL_PROMPT=0 is not enough. It silences git's own prompts, but ssh
// opens /dev/tty itself to ask for a passphrase or a host key, which draws
// over the TUI and races it for keystrokes. Without a terminal ssh falls back
// to a graphical askpass if there is one, and otherwise fails, which the
// caller can report. BatchMode would also stop the prompt, but it disables
// askpass too and means rewriting the user's own ssh command.
//
// It is process-wide rather than an argument because any git command can
// reach the network: in a partial clone even `git log` or `git cat-file` may
// fetch lazily.
func SetDetached(on bool) { detached.Store(on) }

// Apply prepares cmd to run git: the Clean environment, plus detachment from
// the terminal when SetDetached asked for it. Every git command clarity runs
// goes through here.
func Apply(cmd *exec.Cmd) {
	cmd.Env = Clean()
	if detached.Load() {
		detach(cmd)
	}
}
