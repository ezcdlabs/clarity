package refsource_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ezcdlabs/clarity/clarityrefs"
	"github.com/ezcdlabs/clarity/internal/adapters/refsource"
	"github.com/ezcdlabs/clarity/internal/clock"
	"github.com/ezcdlabs/clarity/internal/gittest"
)

// TestSource_Once_ReportsAFailedEventsFetch: the branch arriving is not
// enough. CI passed, this clone fetched that, then CI failed. If the fetch
// bringing the failure breaks, answering from the old events reports green
// on a red trunk, so Once must return the error instead.
func TestSource_Once_ReportsAFailedEventsFetch(t *testing.T) {
	remote := gittest.NewRemote(t)
	clone := remote.NewClone(t)
	ci := remote.NewClone(t)
	sha := headSHA(t, ci.Path)
	report := func(status string, ts int64) {
		t.Helper()
		ev := clarityrefs.Event{Stage: "ci", Status: status, Time: time.Unix(ts, 0)}
		if err := clarityrefs.WriteEvent(ci.Path, "origin", sha, ev); err != nil {
			t.Fatalf("WriteEvent: %v", err)
		}
	}

	report("passed", 1744120000)
	src, err := refsource.New(refsource.Options{
		RepoPath: clone.Path, Remote: "origin", Branch: "main", Limit: 50, Clock: clock.NewFake(),
	})
	if err != nil {
		t.Fatalf("refsource.New: %v", err)
	}
	if _, err := src.Once(); err != nil {
		t.Fatalf("Once with a healthy remote: %v", err)
	}

	report("failed", 1744120060)
	// A leftover lock stops git updating the events ref and nothing else.
	lock := filepath.Join(clone.Path, ".git", "refs", "clarity", "events.lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := src.Once(); err == nil {
		t.Error("Once answered from old events after the events fetch failed, want an error")
	}
}
