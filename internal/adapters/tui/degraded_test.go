package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/ezcdlabs/clarity/internal/core"
)

// TestHeader_DegradedSourceIsMarked: when the source reports itself
// failing, the header must say so — a dashboard quietly showing the last
// good data is exactly the silent-watcher failure the marker exists to
// prevent.
func TestHeader_DegradedSourceIsMarked(t *testing.T) {
	view := core.View{Snapshot: core.Snapshot{RepoName: "app", Degraded: "helper exited 1"}}
	line, _ := renderHeader(view, "", 100, nil, nil, "⠋")
	if !strings.Contains(line, "⚠") || !strings.Contains(line, "source") {
		t.Errorf("header does not mark the degraded source:\n%s", line)
	}

	healthy := core.View{Snapshot: core.Snapshot{RepoName: "app"}}
	if line, _ := renderHeader(healthy, "", 100, nil, nil, "⠋"); strings.Contains(line, "⚠") {
		t.Errorf("a healthy source shows a warning:\n%s", line)
	}
}

// TestView_DegradedReasonIsShown: "source degraded" alone tells the user
// something is wrong but not what to do. The reason takes the spacer row
// under the header, so the body neither moves nor shrinks.
func TestView_DegradedReasonIsShown(t *testing.T) {
	const reason = "can't reach origin: SSH auth failed"
	frame := func(degraded string) []string {
		view := core.DeriveView(core.Snapshot{RepoName: "app", Degraded: degraded}, core.LeadAll, nil)
		m, _ := New().WithSize(80, 24).Update(ViewMsg(view))
		return strings.Split(ansi.Strip(m.View().Content), "\n")
	}

	healthy, degraded := frame(""), frame(reason)
	if strings.TrimSpace(healthy[1]) != "" {
		t.Errorf("row under a healthy header = %q, want blank", healthy[1])
	}
	if !strings.Contains(degraded[1], reason) {
		t.Errorf("row under the header = %q, want the reason", degraded[1])
	}
	if len(healthy) != len(degraded) {
		t.Errorf("the reason changed the frame height: %d rows, was %d", len(degraded), len(healthy))
	}
}

func TestView_LongDegradedReasonIsClipped(t *testing.T) {
	view := core.DeriveView(core.Snapshot{RepoName: "app", Degraded: strings.Repeat("long ", 40)}, core.LeadAll, nil)
	m, _ := New().WithSize(40, 24).Update(ViewMsg(view))
	row := strings.Split(ansi.Strip(m.View().Content), "\n")[1]
	if w := ansi.StringWidth(row); w > 40 {
		t.Errorf("reason row is %d columns wide on a 40-column terminal", w)
	}
}
