package pipeline

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/ha-li/codeograph/internal/extract"
	"github.com/ha-li/codeograph/internal/importer"
)

// write creates a file under root.
func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// goRepo writes a small Go module: main imports store; store/sub is a
// second level.
func goRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/m\n")
	write(t, root, "main.go", "package main\n\nimport \"example.com/m/store\"\n")
	write(t, root, "store/store.go", "package store\n")
	write(t, root, "store/sub/sub.go", "package sub\n")
	return root
}

// fakeSource returns repositories whose closing is counted, and can hold
// an import open until released.
type fakeSource struct {
	root    string
	err     error
	hold    chan struct{} // if not nil, imports wait for it or ctx
	started chan struct{} // closed when an import starts waiting
	closed  atomic.Int32
	made    atomic.Int32
}

func (f *fakeSource) ImportFolder(ctx context.Context, _ string) (*importer.Repo, error) {
	return f.make(ctx)
}

func (f *fakeSource) ImportURL(ctx context.Context, _ string, _ importer.CloneOptions) (*importer.Repo, error) {
	return f.make(ctx)
}

func (f *fakeSource) make(ctx context.Context) (*importer.Repo, error) {
	if f.hold != nil {
		close(f.started)
		select {
		case <-f.hold:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	f.made.Add(1)
	files := []importer.File{{Path: "main.go", Size: 1}}
	return importer.NewRepo("r", f.root, f.root, files, func() error { f.closed.Add(1); return nil }), nil
}

// holdingExtract returns an extractor that waits until released or
// cancelled, and a channel closed once it is waiting.
func holdingExtract(release <-chan struct{}) (extractor, <-chan struct{}) {
	started := make(chan struct{})
	return func(ctx context.Context, _ *importer.Repo) (*extract.Graph, error) {
		close(started)
		select {
		case <-release:
			return &extract.Graph{Files: map[extract.Language]int{}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}, started
}

func TestPipelineRun(t *testing.T) {
	s := New(t.TempDir())
	defer func() { _ = s.Close() }()

	if snap := s.Snapshot(); snap.Repo != nil || snap.Extract != nil || snap.Diagram != nil {
		t.Fatalf("new session = %+v, want empty", snap)
	}
	if _, err := s.Extract(context.Background()); err == nil || err.Error() != "import a repository first" {
		t.Errorf("Extract before import = %v", err)
	}
	if _, err := s.SetDetail(1); err == nil || err.Error() != "extract the repository first" {
		t.Errorf("SetDetail before extract = %v", err)
	}

	imported, err := s.ImportFolder(context.Background(), goRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	if imported.Repo == nil || imported.Repo.FileCount != 4 || imported.Extract != nil || imported.Diagram != nil {
		t.Fatalf("after import = %+v", imported)
	}

	extracted, err := s.Extract(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if extracted.Revision <= imported.Revision {
		t.Errorf("revision did not go up: %d then %d", imported.Revision, extracted.Revision)
	}
	if extracted.Extract == nil || extracted.Extract.Packages != 3 || extracted.Extract.Dependencies != 1 {
		t.Errorf("extract summary = %+v", extracted.Extract)
	}
	// Extracting also simplifies, at the automatic level.
	if d := extracted.Diagram; d == nil || d.Detail != 0 || d.Depth != 2 || d.MaxDepth != 2 {
		t.Fatalf("diagram = %+v, want automatic level 2 of 2", d)
	}

	coarse, err := s.SetDetail(1)
	if err != nil {
		t.Fatal(err)
	}
	if d := coarse.Diagram; d.Detail != 1 || d.Depth != 1 || len(d.Components) != 2 {
		t.Errorf("detail 1 = %+v, want store and store/sub merged", d)
	}
	if coarse.Revision <= extracted.Revision {
		t.Error("revision did not go up on SetDetail")
	}
	if got := s.Snapshot(); got.Revision != coarse.Revision || got.Diagram.Detail != 1 {
		t.Errorf("Snapshot = rev %d detail %d, want the last change", got.Revision, got.Diagram.Detail)
	}
	if neg, _ := s.SetDetail(-4); neg.Diagram.Detail != 0 {
		t.Errorf("negative detail = %d, want automatic", neg.Diagram.Detail)
	}
}

func TestImportReplacesRunAndClosesOldRepo(t *testing.T) {
	src := &fakeSource{root: goRepo(t)}
	s := newSession(src, extract.Extract)
	ctx := context.Background()

	if _, err := s.ImportURL(ctx, "https://example.com/a", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Extract(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetDetail(1); err != nil {
		t.Fatal(err)
	}
	snap, err := s.ImportURL(ctx, "https://example.com/b", "")
	if err != nil {
		t.Fatal(err)
	}
	if src.closed.Load() != 1 {
		t.Errorf("old repo closed %d times, want 1", src.closed.Load())
	}
	// The graph and detail level belonged to the old repository.
	if snap.Extract != nil || snap.Diagram != nil {
		t.Errorf("after a new import = %+v, want no graph", snap)
	}
	if _, err := s.SetDetail(1); err == nil {
		t.Error("SetDetail after a new import: want extract-first")
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if src.closed.Load() != 2 {
		t.Errorf("repos closed %d times after Close, want 2", src.closed.Load())
	}
	if _, err := s.ImportURL(ctx, "https://example.com/c", ""); !errors.Is(err, ErrClosed) {
		t.Errorf("import after Close = %v, want ErrClosed", err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("second Close = %v", err)
	}
}

func TestFailedImportKeepsRun(t *testing.T) {
	src := &fakeSource{root: goRepo(t)}
	s := newSession(src, extract.Extract)
	ctx := context.Background()
	if _, err := s.ImportFolder(ctx, "x"); err != nil {
		t.Fatal(err)
	}
	before, err := s.Extract(ctx)
	if err != nil {
		t.Fatal(err)
	}

	src.err = errors.New("clone failed")
	if _, err := s.ImportURL(ctx, "https://example.com/b", ""); err == nil || err.Error() != "clone failed" {
		t.Fatalf("err = %v", err)
	}
	after := s.Snapshot()
	if after.Revision != before.Revision || after.Diagram == nil || src.closed.Load() != 0 {
		t.Errorf("a failed import changed the run: rev %d -> %d, closed %d", before.Revision, after.Revision, src.closed.Load())
	}
}

// TestImportRefusedWhileExtracting is decision B3: a new import does not
// replace the repository under a running extraction; it is refused.
func TestImportRefusedWhileExtracting(t *testing.T) {
	release := make(chan struct{})
	extractFn, started := holdingExtract(release)
	src := &fakeSource{root: goRepo(t)}
	s := newSession(src, extractFn)
	ctx := context.Background()
	if _, err := s.ImportFolder(ctx, "x"); err != nil {
		t.Fatal(err)
	}

	done := make(chan error)
	go func() { _, err := s.Extract(ctx); done <- err }()
	<-started

	if _, err := s.ImportURL(ctx, "https://example.com/b", ""); !errors.Is(err, ErrBusy) ||
		err.Error() != "another step is running: an extraction is running; wait for it to finish or cancel it" {
		t.Errorf("import during extraction = %v, want ErrBusy", err)
	}
	if _, err := s.Extract(ctx); !errors.Is(err, ErrBusy) {
		t.Errorf("second extraction = %v, want ErrBusy", err)
	}
	if _, err := s.SetDetail(1); !errors.Is(err, ErrBusy) {
		t.Errorf("SetDetail during extraction = %v, want ErrBusy", err)
	}
	if src.closed.Load() != 0 || src.made.Load() != 1 {
		t.Errorf("repo closed %d, made %d during extraction; want 0 and 1", src.closed.Load(), src.made.Load())
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// Idle again: the import goes ahead.
	if _, err := s.ImportURL(ctx, "https://example.com/b", ""); err != nil {
		t.Errorf("import after the extraction = %v", err)
	}
}

func TestExtractRefusedWhileImporting(t *testing.T) {
	src := &fakeSource{root: goRepo(t), hold: make(chan struct{}), started: make(chan struct{})}
	s := newSession(src, extract.Extract)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error)
	go func() { _, err := s.ImportFolder(ctx, "x"); done <- err }()
	<-src.started
	if _, err := s.ImportFolder(context.Background(), "y"); !errors.Is(err, ErrBusy) {
		t.Errorf("second import = %v, want ErrBusy", err)
	}

	// Cancelling the caller's context stops the import and frees the session.
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled import = %v, want context.Canceled", err)
	}
	if snap := s.Snapshot(); snap.Repo != nil {
		t.Errorf("cancelled import left a repo: %+v", snap.Repo)
	}
	if _, err := s.Extract(context.Background()); err == nil || errors.Is(err, ErrBusy) {
		t.Errorf("Extract after the cancelled import = %v, want import-first", err)
	}
}

func TestCloseCancelsRunningExtraction(t *testing.T) {
	extractFn, started := holdingExtract(make(chan struct{}))
	src := &fakeSource{root: goRepo(t)}
	s := newSession(src, extractFn)
	if _, err := s.ImportFolder(context.Background(), "x"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() { _, err := s.Extract(context.Background()); done <- err }()
	<-started

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("extraction after Close = %v, want context.Canceled", err)
	}
	if src.closed.Load() != 1 {
		t.Errorf("repo closed %d times, want 1", src.closed.Load())
	}
}

func TestNewPrunesOldClones(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cache := t.TempDir()
	write(t, cache, cloneSubdir+"/old-123/file", "x")
	write(t, cache, "other-feature/keep", "x")

	_ = New(cache).Close()

	if entries, _ := os.ReadDir(filepath.Join(cache, cloneSubdir)); len(entries) != 0 {
		t.Errorf("old clones not pruned: %v", entries)
	}
	// Only the clone subfolder is the session's: the rest of the cache stays.
	if _, err := os.Stat(filepath.Join(cache, "other-feature", "keep")); err != nil {
		t.Errorf("file outside the clone folder was removed: %v", err)
	}
}

func TestNewCreatesCloneFolder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cache := filepath.Join(t.TempDir(), "Codeograph")
	_ = New(cache).Close()
	if info, err := os.Stat(filepath.Join(cache, cloneSubdir)); err != nil || !info.IsDir() {
		t.Errorf("clone folder not created: %v", err)
	}
}
