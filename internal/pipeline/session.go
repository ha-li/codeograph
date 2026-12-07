// Package pipeline owns the current run of the diagram pipeline: the
// imported repository, its extracted dependency graph, the detail level it
// is simplified at, and the user's edits to the drawing: boxes moved and
// boxes merged. Callers ask for a step (import, extract, set the
// detail level) and get back a Snapshot of the whole run.
//
// One step runs at a time; a second is refused with ErrBusy until the first
// finishes or is cancelled. The session is the only owner of the repository:
// it closes the old one when a new import replaces it, and the current one
// when the session closes.
//
// It has no Wails dependency.
package pipeline

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"sync"

	"github.com/ha-li/codeograph/internal/extract"
	"github.com/ha-li/codeograph/internal/importer"
	"github.com/ha-li/codeograph/internal/simplify"
)

// ErrBusy is returned when a step is asked for while another is running.
var ErrBusy = errors.New("another step is running")

// ErrClosed is returned once the session is closed.
var ErrClosed = errors.New("the session is closed")

// cloneSubdir is the folder inside the cache folder that holds clones.
const cloneSubdir = "repos"

// step is a long-running step of the pipeline.
type step string

const (
	stepImport  step = "an import"
	stepExtract step = "an extraction"
)

// source imports repositories; *importer.Importer is the real one.
type source interface {
	ImportFolder(ctx context.Context, folder string) (*importer.Repo, error)
	ImportURL(ctx context.Context, rawURL string, opts importer.CloneOptions) (*importer.Repo, error)
}

// extractor builds a repository's dependency graph; extract.Extract is the
// real one.
type extractor func(ctx context.Context, repo *importer.Repo) (*extract.Graph, error)

// Session is the current run of the pipeline.
type Session struct {
	src     source
	extract extractor

	mu       sync.Mutex
	revision uint64
	// running is the step in progress, or "" when idle; cancel stops it.
	running step
	cancel  context.CancelFunc
	closed  bool

	repo   *importer.Repo // owned: closed only by the session
	graph  *extract.Graph // nil until extracted; never changed once set
	detail int            // the detail level asked for; 0 is automatic

	// The user's edits, kept until a new import: where they put boxes, by
	// component ID, and the groups of components they merged.
	positions map[string]Position
	merges    [][]string
}

// New returns a session that keeps clones in a subfolder of cacheDir, the
// app's folder for data it can recreate. Clones left by an earlier run are
// deleted.
func New(cacheDir string) *Session {
	imp := importer.New(filepath.Join(cacheDir, cloneSubdir), importer.Options{})
	// Best effort: a leftover clone is only wasted disk space.
	_ = imp.Prune()
	return newSession(imp, extract.Extract)
}

func newSession(src source, extract extractor) *Session {
	return &Session{src: src, extract: extract}
}

// ImportFolder imports the repository in a local folder, replacing the
// current run.
func (s *Session) ImportFolder(ctx context.Context, folder string) (Snapshot, error) {
	return s.importRepo(ctx, func(ctx context.Context) (*importer.Repo, error) {
		return s.src.ImportFolder(ctx, folder)
	})
}

// ImportURL clones the repository at rawURL, optionally at a branch, and
// imports it, replacing the current run.
func (s *Session) ImportURL(ctx context.Context, rawURL, branch string) (Snapshot, error) {
	return s.importRepo(ctx, func(ctx context.Context) (*importer.Repo, error) {
		return s.src.ImportURL(ctx, rawURL, importer.CloneOptions{Branch: branch})
	})
}

func (s *Session) importRepo(ctx context.Context, do func(context.Context) (*importer.Repo, error)) (Snapshot, error) {
	ctx, err := s.start(ctx, stepImport, nil)
	if err != nil {
		return Snapshot{}, err
	}
	repo, err := do(ctx)

	s.mu.Lock()
	s.stop()
	if err != nil {
		s.mu.Unlock()
		return Snapshot{}, err
	}
	if s.closed {
		s.mu.Unlock()
		_ = repo.Close()
		return Snapshot{}, ErrClosed
	}
	previous := s.repo
	s.repo, s.graph, s.detail = repo, nil, 0
	s.positions, s.merges = nil, nil
	s.revision++
	snap := s.snapshot()
	s.mu.Unlock()

	// Best effort: a leftover clone is only wasted disk space, and New
	// prunes it on the next start. No step can be using it: steps run one
	// at a time.
	_ = previous.Close()
	return snap, nil
}

// Extract reads the current repository's dependency graph. The snapshot
// it returns includes the graph simplified at the automatic detail level.
func (s *Session) Extract(ctx context.Context) (Snapshot, error) {
	var repo *importer.Repo
	ctx, err := s.start(ctx, stepExtract, func() error {
		if s.repo == nil {
			return errors.New("import a repository first")
		}
		repo = s.repo
		return nil
	})
	if err != nil {
		return Snapshot{}, err
	}
	// The repository cannot change or close while this runs: imports are
	// refused until it stops, and Close cancels it first.
	g, err := s.extract(ctx, repo)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop()
	if err != nil {
		return Snapshot{}, err
	}
	if s.closed {
		return Snapshot{}, ErrClosed
	}
	s.graph, s.detail = g, 0
	s.revision++
	return s.snapshot(), nil
}

// SetDetail simplifies the graph at a detail level: how many folder levels
// name a component. 0 picks one automatically.
func (s *Session) SetDetail(detail int) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.idle(); err != nil {
		return Snapshot{}, err
	}
	if s.graph == nil {
		return Snapshot{}, errors.New("extract the repository first")
	}
	s.detail = max(detail, 0)
	s.revision++
	return s.snapshot(), nil
}

// Move records where the user put a box in the drawing. Like every edit, it
// is kept across detail levels and extractions until a new import.
func (s *Session) Move(id string, x, y float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.edit(); err != nil {
		return err
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
		return fmt.Errorf("cannot move %q to (%v, %v)", id, x, y)
	}
	if s.positions == nil {
		s.positions = map[string]Position{}
	}
	s.positions[id] = Position{X: x, Y: y}
	s.revision++
	return nil
}

// Merge joins the boxes with ids into one. A merged box among them adds
// its members. The new box takes the place of the first member the user
// moved, if any.
func (s *Session) Merge(ids []string) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.edit(); err != nil {
		return Snapshot{}, err
	}
	group, err := simplify.MergeGroup(s.diagram(), ids)
	if err != nil {
		return Snapshot{}, err
	}
	// Groups that share a member become part of the new one, so each
	// component is in one group at most.
	var kept [][]string
	for _, g := range s.merges {
		if slices.ContainsFunc(g, func(id string) bool { return slices.Contains(group, id) }) {
			group = append(group, g...)
			delete(s.positions, simplify.MergedID(g))
		} else {
			kept = append(kept, g)
		}
	}
	slices.Sort(group)
	group = slices.Compact(group)
	for _, id := range ids {
		if p, ok := s.positions[id]; ok {
			if s.positions == nil {
				s.positions = map[string]Position{}
			}
			s.positions[simplify.MergedID(group)] = p
			break
		}
	}
	s.merges = append(kept, group)
	s.revision++
	return s.snapshot(), nil
}

// Split undoes the merge that made the box with id.
func (s *Session) Split(id string) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.edit(); err != nil {
		return Snapshot{}, err
	}
	i := slices.IndexFunc(s.merges, func(g []string) bool { return simplify.MergedID(g) == id })
	if i < 0 {
		return Snapshot{}, fmt.Errorf("%q is not a merged box", id)
	}
	s.merges = slices.Delete(s.merges, i, i+1)
	delete(s.positions, id)
	s.revision++
	return s.snapshot(), nil
}

// ResetLayout forgets where the user moved boxes, so they are placed
// automatically again. Merges stay.
func (s *Session) ResetLayout() (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.edit(); err != nil {
		return Snapshot{}, err
	}
	s.positions = nil
	s.revision++
	return s.snapshot(), nil
}

// edit reports why the drawing cannot be edited now, if it cannot. Call it
// with mu held.
func (s *Session) edit() error {
	if err := s.idle(); err != nil {
		return err
	}
	if s.graph == nil {
		return errors.New("extract the repository first")
	}
	return nil
}

// Snapshot returns the current run.
func (s *Session) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

// Close cancels any running step and releases the repository, deleting it
// if it was cloned. Every later step returns ErrClosed.
func (s *Session) Close() error {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.closed = true
	repo := s.repo
	s.repo, s.graph = nil, nil
	s.revision++
	s.mu.Unlock()
	return repo.Close()
}

// start marks a step as running, if the session is idle and ready, if not
// nil, returns no error, and returns the context to run it with. ready runs
// with mu held, so what it reads cannot change before the step is marked.
func (s *Session) start(ctx context.Context, st step, ready func() error) (context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.idle(); err != nil {
		return nil, err
	}
	if ready != nil {
		if err := ready(); err != nil {
			return nil, err
		}
	}
	ctx, s.cancel = context.WithCancel(ctx)
	s.running = st
	return ctx, nil
}

// stop marks the running step as finished. Call it with mu held.
func (s *Session) stop() {
	if s.cancel != nil {
		s.cancel()
	}
	s.running, s.cancel = "", nil
}

// idle reports why no step can start now, if one cannot. Call it with mu
// held.
func (s *Session) idle() error {
	if s.closed {
		return ErrClosed
	}
	if s.running != "" {
		return fmt.Errorf("%w: %s is running; wait for it to finish or cancel it", ErrBusy, s.running)
	}
	return nil
}

// snapshot builds the Snapshot of the current state. Call it with mu held.
func (s *Session) snapshot() Snapshot {
	snap := Snapshot{Revision: s.revision, Positions: maps.Clone(s.positions)}
	if snap.Positions == nil {
		snap.Positions = map[string]Position{}
	}
	if s.repo != nil {
		snap.Repo = summarizeRepo(s.repo)
	}
	if s.graph != nil {
		snap.Extract = summarizeGraph(s.graph)
		snap.Diagram = viewDiagram(s.diagram(), s.detail)
	}
	return snap
}

// diagram simplifies the graph with the user's merges. Call it with mu
// held, once the graph is extracted.
func (s *Session) diagram() *simplify.Diagram {
	return simplify.Simplify(s.graph, simplify.Options{Depth: s.detail, Merges: s.merges})
}
