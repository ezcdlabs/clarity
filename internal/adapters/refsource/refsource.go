// Package refsource is the Source adapter that reads commits and
// clarity events from a local git repository's remote-tracking refs.
// It polls the remote with `git ls-remote`, fetches when the branch
// tip or events ref has moved, and emits a core.Snapshot per change.
//
// Implements core.Source.
package refsource

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ezcdlabs/clarity/clarityrefs"
	"github.com/ezcdlabs/clarity/internal/clock"
	"github.com/ezcdlabs/clarity/internal/core"
	"github.com/ezcdlabs/clarity/internal/fetchfail"
	"github.com/ezcdlabs/clarity/internal/gitenv"
	"github.com/ezcdlabs/clarity/internal/gitlog"
	"github.com/ezcdlabs/clarity/internal/refs"
)

// Options configures a Source.
type Options struct {
	RepoPath string
	Remote   string // defaults to "origin"
	Branch   string // defaults to "main"
	// RepoName is stamped onto every emitted Snapshot so downstream
	// Renderers can label their header without their own constructor
	// argument. Falls back to filepath.Base(RepoPath) when empty.
	RepoName string
	Interval time.Duration // defaults to 5s
	Limit    int           // max commits per snapshot; defaults to 50
	Clock    clock.Clock   // defaults to clock.Real()
}

// Source polls the configured remote and emits a Snapshot whenever the
// branch tip or events ref changes. Satisfies core.Source.
type Source struct {
	opts Options
}

// New returns a configured Source. As a side effect it registers the
// clarity fetch refspec on the named remote (idempotent; no-op when the
// remote hasn't published any events yet) so subsequent `git fetch`
// invocations carry the events ref without any per-call refspec flags.
func New(opts Options) (*Source, error) {
	if opts.Remote == "" {
		opts.Remote = "origin"
	}
	if opts.Branch == "" {
		opts.Branch = "main"
	}
	if opts.Interval == 0 {
		opts.Interval = 5 * time.Second
	}
	if opts.Limit == 0 {
		opts.Limit = 50
	}
	if opts.Clock == nil {
		opts.Clock = clock.Real()
	}
	if opts.RepoName == "" {
		opts.RepoName = filepath.Base(opts.RepoPath)
	}
	if err := refs.EnsureClarityFetchRefspec(opts.RepoPath, opts.Remote); err != nil {
		return nil, fmt.Errorf("configure clarity fetch refspec: %w", err)
	}
	return &Source{opts: opts}, nil
}

// Validate reports whether the source can produce a snapshot at all — in
// practice, whether the configured branch resolves to a ref.
//
// It exists because Watch cannot say so itself: its channel carries only
// snapshots, and a watcher that loses the network keeps rendering the last
// state it knew, marked Degraded. Applied before
// any first state exists, that policy turns "the branch does not exist" —
// the "main" default on a master-trunk repo — into a TUI that hangs blank
// forever. Callers pre-flight with Validate, exactly as buildSource already
// does for the ghsource path.
//
// The fetch comes first, best-effort like Watch's own: a branch with no
// local ref but alive on the remote is watchable, because the first fetch
// materialises its remote-tracking ref. Best-effort, because offline with
// local refs in place is also watchable.
func (s *Source) Validate(context.Context) error {
	_, _ = fetchAll(s.opts.RepoPath, s.opts.Remote, s.opts.Branch)
	if _, _, err := gitlog.Walk(s.opts.RepoPath, s.opts.Branch, 1); err != nil {
		return err
	}
	return nil
}

// Watch starts a polling goroutine and returns a channel of snapshots.
// The first snapshot is emitted immediately after the initial fetch;
// subsequent snapshots are only emitted when the branch tip or events
// ref has moved on the remote, or when the remote becomes unreachable or
// reachable again. While it is unreachable the last known state stays up,
// marked Degraded with the reason. The channel is closed when ctx is
// cancelled.
func (s *Source) Watch(ctx context.Context) <-chan core.Snapshot {
	out := make(chan core.Snapshot, 1)
	go func() {
		defer close(out)

		branchRemoteRef := "refs/heads/" + s.opts.Branch
		watched := []string{branchRemoteRef, clarityrefs.EventsRef}

		// failure is what the last emitted snapshot said about the remote;
		// "" when it was reachable.
		failure := s.fetchForWatch()
		if !s.emit(ctx, out, failure) {
			return
		}
		lastRefs, _ := lsRemote(s.opts.RepoPath, s.opts.Remote, watched...)

		for {
			select {
			case <-ctx.Done():
				return
			case <-s.opts.Clock.After(s.opts.Interval):
			}

			current, err := lsRemote(s.opts.RepoPath, s.opts.Remote, watched...)
			if err != nil {
				now := fetchfail.Describe(s.opts.Remote, err)
				if now != failure {
					failure = now
					if !s.emit(ctx, out, failure) {
						return
					}
				}
				continue
			}
			// After a failure, fetch even if no ref moved: the failed fetch
			// may be the one that would have brought these refs in.
			moved := !refsEqual(current, lastRefs)
			if !moved && failure == "" {
				continue
			}

			now := s.fetchForWatch()
			if moved || now != failure {
				failure = now
				if !s.emit(ctx, out, failure) {
					return
				}
			}
			lastRefs = current
		}
	}()
	return out
}

// fetchForWatch fetches everything a snapshot is built from and describes
// what stopped it, or returns "" when nothing did.
func (s *Source) fetchForWatch() string {
	branchErr, eventsErr := fetchAll(s.opts.RepoPath, s.opts.Remote, s.opts.Branch)
	if branchErr != nil {
		return fetchfail.Describe(s.opts.Remote, branchErr)
	}
	return fetchfail.Describe(s.opts.Remote, eventsErr)
}

func (s *Source) emit(ctx context.Context, out chan<- core.Snapshot, failure string) bool {
	snap, err := BuildSnapshot(s.opts.RepoPath, s.opts.Branch, s.opts.Limit)
	if err != nil {
		return true
	}
	snap.RepoName = s.opts.RepoName
	snap.Degraded = failure
	select {
	case out <- snap:
		return true
	case <-ctx.Done():
		return false
	}
}

// fetchAll updates the remote-tracking branch and the clarity events ref.
// The branch and events ref are fetched in separate invocations because
// `git fetch` with multiple refspecs aborts the whole command if any one
// of them is missing on the remote (common until the first event is reported).
//
// The two failures come back separately because callers weigh them
// differently: Watch reports either, Once only fails on the branch.
func fetchAll(repoPath, remote, branch string) (branchErr, eventsErr error) {
	if err := runFetch(repoPath, remote,
		"+refs/heads/"+branch+":refs/remotes/"+remote+"/"+branch); err != nil {
		return fmt.Errorf("fetch branch: %w", err), nil
	}
	// Via clarityrefs rather than runFetch: the events ref is read back
	// through go-git, so it has to arrive with its blobs even when the working
	// copy is a partial clone. The branch fetch above has no such requirement
	// — only commit metadata is read from it, never file contents.
	return nil, clarityrefs.FetchEventsRef(repoPath, remote)
}

func runFetch(repoPath, remote, refspec string) error {
	cmd := exec.Command("git", "fetch", remote, refspec)
	cmd.Dir = repoPath
	gitenv.Apply(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "couldn't find remote ref") {
			return nil
		}
		return fmt.Errorf("fetch: %w\n%s", err, gitenv.Redact(string(out)))
	}
	return nil
}

// lsRemote returns refname → SHA for the requested refs as the remote
// currently sees them. Missing refs are simply absent from the result.
func lsRemote(repoPath, remote string, refs ...string) (map[string]string, error) {
	args := append([]string{"ls-remote", remote}, refs...)
	cmd := exec.Command("git", args...)
	cmd.Dir = repoPath
	gitenv.Apply(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ls-remote: %w\n%s", err, gitenv.Redact(stderr.String()))
	}
	result := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 {
			result[fields[1]] = fields[0]
		}
	}
	return result, nil
}

func refsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Once fetches and builds a single snapshot, returning the fetch error that
// Watch only marks the snapshot with.
//
// The two have different requirements, and the difference is the whole point
// of this method. A watcher that loses the network should keep rendering the
// last state it knew rather than blank the view, so Watch re-emits
// from local refs with the failure named. `git clarity check` has to answer a question
// about the remote *right now*: doing the same thing there means gating a push
// on stale refs, and reporting green because the fetch that would have found
// the breakage never ran.
func (s *Source) Once() (core.Snapshot, error) {
	if err, _ := fetchAll(s.opts.RepoPath, s.opts.Remote, s.opts.Branch); err != nil {
		return core.Snapshot{}, err
	}
	snap, err := BuildSnapshot(s.opts.RepoPath, s.opts.Branch, s.opts.Limit)
	if err != nil {
		return core.Snapshot{}, err
	}
	snap.RepoName = s.opts.RepoName
	return snap, nil
}
