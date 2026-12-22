// Package fetchfail turns a failed git network call into the one line a
// dashboard has room for: what went wrong and, where there is one, the
// remedy.
package fetchfail

import (
	"strings"

	"github.com/ezcdlabs/clarity/internal/gitenv"
)

// kinds maps text git or ssh prints to what the user should be told, first
// match wins. The matches are safe because gitenv pins git to the C locale.
var kinds = []struct {
	reason  string
	matches []string
}{
	// ssh reports a locked key and a refused key identically, so the advice
	// has to be conditional.
	{"SSH auth failed; if the key has a passphrase, `ssh-add` it",
		[]string{"Permission denied (", "Too many authentication failures"}},
	{"SSH host key not verified; run `git fetch` in a terminal",
		[]string{"Host key verification failed"}},
	{"git credentials missing or rejected; run `git fetch` in a terminal",
		[]string{"terminal prompts disabled", "could not read Username", "could not read Password", "Authentication failed for"}},
	{"no connection to the server",
		[]string{"Could not resolve host", "Connection refused", "Connection timed out", "Operation timed out",
			"No route to host", "Network is unreachable", "Failed to connect", "Couldn't connect"}},
}

// genericLine is what git adds after every transport failure. It never says
// why, so any other line is preferred.
const genericLine = "Could not read from remote repository."

// Describe explains why remote could not be read, or returns "" for a nil
// error. err's text must include git's output.
func Describe(remote string, err error) string {
	if err == nil {
		return ""
	}
	return "can't reach " + remote + ": " + reason(gitenv.Redact(err.Error()))
}

func reason(text string) string {
	for _, k := range kinds {
		for _, m := range k.matches {
			if strings.Contains(text, m) {
				return k.reason
			}
		}
	}
	generic := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"fatal: ", "ERROR: "} {
			msg, ok := strings.CutPrefix(line, prefix)
			if !ok {
				continue
			}
			if msg != genericLine {
				return msg
			}
			generic = true
		}
	}
	if generic {
		return genericLine
	}
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return first
}
