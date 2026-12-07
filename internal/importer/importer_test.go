package importer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ha-li/codeograph/internal/importer/git"
)

// fakeCloner "clones" by creating a folder with one file in workDir, so
// URL imports can be tested without git or a network. The git package tests
// real cloning.
type fakeCloner struct {
	workDir  string
	cloneErr error
	branch   string // the branch of the last clone
	removed  []string
	pruned   bool
}

func (f *fakeCloner) Clone(_ context.Context, rawURL string, opts git.CloneOptions) (string, error) {
	if f.cloneErr != nil {
		return "", f.cloneErr
	}
	f.branch = opts.Branch
	dir, err := os.MkdirTemp(f.workDir, git.RepoName(rawURL)+"-")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		return "", err
	}
	return dir, nil
}

func (f *fakeCloner) Remove(dir string) error {
	f.removed = append(f.removed, dir)
	return os.RemoveAll(dir)
}

func (f *fakeCloner) Prune() error {
	f.pruned = true
	return nil
}

func newFake(t *testing.T) (*Importer, *fakeCloner) {
	t.Helper()
	fake := &fakeCloner{workDir: t.TempDir()}
	return &Importer{git: fake, opts: Options{}.WithDefaults()}, fake
}

func TestImportURL(t *testing.T) {
	imp, fake := newFake(t)

	repo, err := imp.ImportURL(context.Background(), "https://user:secret@github.com/owner/myrepo.git", CloneOptions{Branch: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if repo.Name != "myrepo" {
		t.Errorf("Name = %q, want myrepo", repo.Name)
	}
	if repo.Source != "https://***@github.com/owner/myrepo.git" {
		t.Errorf("Source = %q, want the URL without credentials", repo.Source)
	}
	if fake.branch != "dev" {
		t.Errorf("branch = %q, want dev", fake.branch)
	}
	if len(repo.Files) != 1 || repo.Files[0].Path != "main.go" {
		t.Errorf("Files = %+v, want main.go", repo.Files)
	}

	// Close deletes the clone, once.
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(repo.Root); !os.IsNotExist(err) {
		t.Errorf("clone still on disk after Close: %v", err)
	}
	if err := repo.Close(); err != nil {
		t.Errorf("second Close = %v", err)
	}
	if len(fake.removed) != 1 {
		t.Errorf("Remove called %d times, want 1", len(fake.removed))
	}
}

func TestImportURLCloneError(t *testing.T) {
	imp, fake := newFake(t)
	fake.cloneErr = errors.New("clone failed")
	if _, err := imp.ImportURL(context.Background(), "https://github.com/o/r", CloneOptions{}); !errors.Is(err, fake.cloneErr) {
		t.Errorf("err = %v, want the clone error", err)
	}
}

func TestImportURLScanErrorRemovesClone(t *testing.T) {
	imp, fake := newFake(t)
	// The clone has two files, over a limit of one.
	imp.opts.MaxFiles = 1
	imp.git = &bigCloner{fakeCloner: fake}

	if _, err := imp.ImportURL(context.Background(), "https://github.com/o/r", CloneOptions{}); !errors.Is(err, ErrTooManyFiles) {
		t.Fatalf("err = %v, want ErrTooManyFiles", err)
	}
	if len(fake.removed) != 1 {
		t.Fatalf("clone not removed after a failed scan")
	}
	if _, err := os.Stat(fake.removed[0]); !os.IsNotExist(err) {
		t.Errorf("clone still on disk: %v", err)
	}
}

// bigCloner makes clones with two files.
type bigCloner struct{ *fakeCloner }

func (b *bigCloner) Clone(ctx context.Context, rawURL string, opts git.CloneOptions) (string, error) {
	dir, err := b.fakeCloner.Clone(ctx, rawURL, opts)
	if err != nil {
		return "", err
	}
	return dir, os.WriteFile(filepath.Join(dir, "extra.go"), []byte("package main\n"), 0o644)
}

func TestImportURLWithoutGit(t *testing.T) {
	imp := &Importer{gitErr: errors.New("not found")}
	if _, err := imp.ImportURL(context.Background(), "https://github.com/o/r", CloneOptions{}); !errors.Is(err, ErrGitUnavailable) {
		t.Errorf("err = %v, want ErrGitUnavailable", err)
	}
	if err := imp.Prune(); err != nil {
		t.Errorf("Prune without git = %v, want nil", err)
	}
}

func TestImportRejectsEmptyInput(t *testing.T) {
	imp, _ := newFake(t)
	if _, err := imp.ImportFolder(context.Background(), " "); err == nil || err.Error() != "choose a folder to import" {
		t.Errorf("ImportFolder(\" \") = %v, want choose-a-folder", err)
	}
	if _, err := imp.ImportURL(context.Background(), " ", CloneOptions{}); err == nil || err.Error() != "enter a repository URL" {
		t.Errorf("ImportURL(\" \") = %v, want enter-a-URL", err)
	}
	// An empty URL is reported as such even when git is missing.
	noGit := &Importer{gitErr: errors.New("not found")}
	if _, err := noGit.ImportURL(context.Background(), "", CloneOptions{}); err == nil || err.Error() != "enter a repository URL" {
		t.Errorf("ImportURL without git = %v, want enter-a-URL", err)
	}
}

func TestImportTrimsInput(t *testing.T) {
	imp, fake := newFake(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo, err := imp.ImportFolder(context.Background(), "  "+root+"\n")
	if err != nil || repo.Root != root {
		t.Fatalf("ImportFolder with spaces = %v, %v; want root %s", repo, err, root)
	}
	repo, err = imp.ImportURL(context.Background(), " https://github.com/o/r ", CloneOptions{Branch: " dev "})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = repo.Close() }()
	if fake.branch != "dev" || repo.Source != "https://github.com/o/r" {
		t.Errorf("branch = %q source = %q, want trimmed", fake.branch, repo.Source)
	}
}

func TestNewRepoCloseRunsCleanupOnce(t *testing.T) {
	calls := 0
	repo := NewRepo("r", t.TempDir(), "src", nil, func() error { calls++; return nil })
	_ = repo.Close()
	_ = repo.Close()
	if calls != 1 {
		t.Errorf("cleanup ran %d times, want 1", calls)
	}
}

func TestImportFolderCloseKeepsFolder(t *testing.T) {
	imp, _ := newFake(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo, err := imp.ImportFolder(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.go")); err != nil {
		t.Errorf("Close touched the imported folder: %v", err)
	}
}

func TestPrune(t *testing.T) {
	imp, fake := newFake(t)
	if err := imp.Prune(); err != nil || !fake.pruned {
		t.Errorf("Prune: err=%v pruned=%v", err, fake.pruned)
	}
}

func TestCloseNilRepo(t *testing.T) {
	var r *Repo
	if err := r.Close(); err != nil {
		t.Errorf("nil Close = %v", err)
	}
}

func TestNewWithRealGit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "repos")
	imp := New(dir, Options{})
	if imp.git == nil {
		t.Skip("git not installed")
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Errorf("clone folder not created: %v", err)
	}
	if imp.opts.MaxFiles != DefaultMaxFiles {
		t.Errorf("options not defaulted: %+v", imp.opts)
	}
}
