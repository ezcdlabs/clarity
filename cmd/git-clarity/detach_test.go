//go:build unix

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ezcdlabs/clarity/internal/core"
	"github.com/ezcdlabs/clarity/internal/gitenv"
	"github.com/ezcdlabs/clarity/internal/gittest"
)

// TestStartDashboard_SSHNeverSharesTheTerminal drives the TUI's real startup
// against an SSH remote and records the process group of every ssh it spawns.
// Any that share ours could still open /dev/tty and prompt over the TUI.
func TestStartDashboard_SSHNeverSharesTheTerminal(t *testing.T) {
	t.Cleanup(func() { gitenv.SetDetached(false) })
	writer := gittest.NewRemote(t).NewClone(t)
	writer.WriteFile(".clarity", "[clarity]\n")
	writer.CommitAll("clarity: set up")
	writer.Push("main")
	gittest.SetRemoteURL(t, writer.Path, "origin", "ssh://git@example.invalid/repo.git")

	log := filepath.Join(t.TempDir(), "pgids")
	t.Setenv("GIT_SSH_COMMAND", fmt.Sprintf(
		"ps -o pgid= -p $$ >> '%s'; echo 'Permission denied (publickey).' >&2; exit 255; :", log))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	views := make(chan core.View)
	done := make(chan struct{})
	go func() {
		defer close(done)
		startDashboard(ctx, rootOptions{limit: 10, cacheDir: t.TempDir()}, writer.Path, make(chan any, 8), nil, views)
	}()
	select {
	case v := <-views:
		if !strings.Contains(v.Snapshot.Degraded, "ssh-add") {
			t.Errorf("Degraded = %q, want the SSH remedy", v.Snapshot.Degraded)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no view arrived")
	}
	cancel()
	<-done

	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("no ssh was spawned: %v", err)
	}
	for _, line := range strings.Fields(string(data)) {
		if pgid, err := strconv.Atoi(line); err != nil || pgid == syscall.Getpgrp() {
			t.Errorf("an ssh ran attached to the terminal (pgid %q)", line)
		}
	}
}
