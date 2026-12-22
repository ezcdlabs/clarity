package fetchfail_test

import (
	"errors"
	"testing"

	"github.com/ezcdlabs/clarity/internal/fetchfail"
)

const (
	sshAuth = "can't reach origin: SSH auth failed; if the key has a passphrase, `ssh-add` it"
	hostKey = "can't reach origin: SSH host key not verified; run `git fetch` in a terminal"
	https   = "can't reach origin: git credentials missing or rejected; run `git fetch` in a terminal"
	network = "can't reach origin: no connection to the server"
	generic = "\nfatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists."
)

func TestDescribe(t *testing.T) {
	tests := []struct{ name, err, want string }{
		{"key refused or locked", "fetch: exit status 128\ngit@github.com: Permission denied (publickey)." + generic, sshAuth},
		{"several methods refused", "me@host: Permission denied (publickey,password)." + generic, sshAuth},
		{"agent offers too many keys", "Received disconnect from 1.2.3.4 port 22:2: Too many authentication failures" + generic, sshAuth},
		{"unknown host", "No ED25519 host key is known for h and you have requested strict checking.\nHost key verification failed." + generic, hostKey},
		{"https without credentials", "fatal: could not read Username for 'https://github.com': terminal prompts disabled", https},
		{"https rejected", "remote: Invalid username or password.\nfatal: Authentication failed for 'https://github.com/a/b/'", https},
		{"ssh dns", "ssh: Could not resolve hostname github.com: Temporary failure in name resolution" + generic, network},
		{"https dns", "fatal: unable to access 'https://github.com/a/b/': Could not resolve host: github.com", network},
		{"refused", "ssh: connect to host h port 22: Connection refused" + generic, network},
		{"timed out", "ssh: connect to host h port 22: Connection timed out" + generic, network},
		{"no route", "ssh: connect to host h port 22: No route to host" + generic, network},
		{"network down", "ssh: connect to host h port 22: Network is unreachable" + generic, network},
		{"https connect", "fatal: unable to access 'https://h/a/': Failed to connect to h port 443 after 2 ms: Couldn't connect to server", network},
		{"forge says why", "ERROR: Repository not found." + generic, "can't reach origin: Repository not found."},
		{"unrecognised fatal", "fetch: exit status 128\nfatal: '/gone' does not appear to be a git repository" + generic, "can't reach origin: '/gone' does not appear to be a git repository"},
		{"only the generic line", "fetch: exit status 128" + generic, "can't reach origin: Could not read from remote repository."},
		{"no git output", "exec: \"git\": executable file not found in $PATH", "can't reach origin: exec: \"git\": executable file not found in $PATH"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fetchfail.Describe("origin", errors.New(tt.err)); got != tt.want {
				t.Errorf("Describe()\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestDescribe_NoError(t *testing.T) {
	if got := fetchfail.Describe("origin", nil); got != "" {
		t.Errorf("Describe(nil) = %q, want empty", got)
	}
}

// The advice only helps if it survives the narrowest common terminal, where
// the TUI indents the line by two.
func TestDescribe_PassphraseAdviceFitsEightyColumns(t *testing.T) {
	if n := len(fetchfail.Describe("origin", errors.New("Permission denied (publickey)."))) + 2; n > 80 {
		t.Errorf("passphrase advice takes %d columns, want at most 80", n)
	}
}
