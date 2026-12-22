package refsource_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ezcdlabs/clarity/internal/clock"
	"github.com/ezcdlabs/clarity/internal/gittest"
)

// TestSource_Watch_FirstFetchFails_SaysSo: starting up with a locked SSH key
// used to paint the local commits with no sign that nothing had been fetched.
func TestSource_Watch_FirstFetchFails_SaysSo(t *testing.T) {
	remote := gittest.NewRemote(t)
	clone := remote.NewClone(t)
	gittest.SetRemoteURL(t, clone.Path, "origin", "ssh://git@example.invalid/repo.git")
	t.Setenv("GIT_SSH_COMMAND", "echo 'git@example.invalid: Permission denied (publickey).' >&2; exit 255; :")

	ch, _ := startSource(t, clone.Path, clock.NewFake())

	snap := waitForSnapshot(t, ch)
	if len(snap.Commits) == 0 {
		t.Error("the last known commits must stay on screen")
	}
	if !strings.Contains(snap.Degraded, "SSH auth failed") || !strings.Contains(snap.Degraded, "ssh-add") {
		t.Errorf("Degraded = %q, want the SSH failure and its remedy", snap.Degraded)
	}
}

// TestSource_Watch_LosesAndRegainsRemote: one warning when the remote goes
// away, silence while it stays away, and the warning lifted when it returns,
// even though no ref moved in between.
func TestSource_Watch_LosesAndRegainsRemote(t *testing.T) {
	remote := gittest.NewRemote(t)
	clone := remote.NewClone(t)
	fake := clock.NewFake()
	ch, _ := startSource(t, clone.Path, fake)

	if snap := waitForSnapshot(t, ch); snap.Degraded != "" {
		t.Fatalf("Degraded = %q with a healthy remote", snap.Degraded)
	}
	waitForTimer(t, fake)

	gittest.SetRemoteURL(t, clone.Path, "origin", filepath.Join(t.TempDir(), "gone"))
	fake.Advance(testInterval)
	lost := waitForSnapshot(t, ch)
	if !strings.Contains(lost.Degraded, "can't reach origin") {
		t.Errorf("Degraded = %q, want it to name the unreachable remote", lost.Degraded)
	}
	if len(lost.Commits) == 0 {
		t.Error("the last known commits must stay on screen")
	}
	waitForTimer(t, fake)

	fake.Advance(testInterval)
	waitForTimer(t, fake)
	select {
	case snap := <-ch:
		t.Fatalf("the same failure was emitted twice: %q", snap.Degraded)
	default:
	}

	gittest.SetRemoteURL(t, clone.Path, "origin", remote.URL())
	fake.Advance(testInterval)
	if snap := waitForSnapshot(t, ch); snap.Degraded != "" {
		t.Errorf("Degraded = %q after the remote came back", snap.Degraded)
	}
}
