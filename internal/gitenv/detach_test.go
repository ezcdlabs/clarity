//go:build unix

package gitenv_test

import (
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/ezcdlabs/clarity/internal/gitenv"
)

// childGroup runs a child prepared by Apply and returns its process group. A
// session leader always leads its own group, so a child still sharing ours
// was not detached.
func childGroup(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("sh", "-c", "ps -o pgid= -p $$")
	gitenv.Apply(cmd)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run child: %v", err)
	}
	pgid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("parse pgid %q: %v", out, err)
	}
	return pgid
}

// TestApply_DetachedChildLosesTheTerminal: GIT_TERMINAL_PROMPT=0 silences
// git, but ssh opens /dev/tty for itself. Only a new session, which has no
// controlling terminal, keeps its passphrase prompt off the TUI's screen.
func TestApply_DetachedChildLosesTheTerminal(t *testing.T) {
	gitenv.SetDetached(true)
	t.Cleanup(func() { gitenv.SetDetached(false) })

	cmd := exec.Command("true")
	gitenv.Apply(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Fatal("a detached command must start its own session; a new process group alone keeps the terminal")
	}
	if got := childGroup(t); got == syscall.Getpgrp() {
		t.Error("the child still runs in our process group")
	}
}

// TestApply_AttachedByDefault: report, check and plain mode own no screen, so
// a passphrase prompt there is legitimate and must keep working.
func TestApply_AttachedByDefault(t *testing.T) {
	if got := childGroup(t); got != syscall.Getpgrp() {
		t.Error("the child was detached without anyone asking for it")
	}
}

func TestApply_SetsTheCleanEnvironment(t *testing.T) {
	t.Setenv("GIT_DIR", "/bad/path")
	cmd := exec.Command("true")
	gitenv.Apply(cmd)
	if !slices.Contains(cmd.Env, "GIT_TERMINAL_PROMPT=0") || slices.Contains(cmd.Env, "GIT_DIR=/bad/path") {
		t.Errorf("Apply did not set the Clean environment: %v", cmd.Env)
	}
}
