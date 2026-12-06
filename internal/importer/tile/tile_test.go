package tile

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/ha-li/codeograph/internal/importer"
)

func write(t *testing.T, root, rel string, size int) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func noFolder() (string, error) { return "", nil }

func TestSummarize(t *testing.T) {
	repo := &importer.Repo{
		Name:   "r",
		Source: "/src/r",
		Files: []importer.File{
			{Path: "main.go", Size: 10},
			{Path: "Makefile", Size: 5},
			{Path: "internal/a/a.go", Size: 1},
			{Path: "internal/b/b.go", Size: 1},
			{Path: "frontend/src/App.tsx", Size: 1},
			{Path: "frontend/.gitignore", Size: 1},
		},
	}
	got := Summarize(repo)
	want := &RepoSummary{
		Name:       "r",
		Source:     "/src/r",
		FileCount:  6,
		TotalBytes: 19,
		TopFolders: []Count{{"frontend", 2}, {"internal", 2}},
		FileTypes:  []Count{{".go", 3}, {".gitignore", 1}, {".tsx", 1}, {"Makefile", 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Summarize =\n%+v\nwant\n%+v", got, want)
	}
}

func TestTopLimitsAndOrders(t *testing.T) {
	got := top(map[string]int{"a": 1, "b": 5, "c": 5, "d": 2, "e": 3, "f": 4, "g": 1}, 5)
	want := []Count{{"b", 5}, {"c", 5}, {"f", 4}, {"e", 3}, {"d", 2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("top = %v, want %v", got, want)
	}
}

func TestImportFolder(t *testing.T) {
	root := t.TempDir()
	write(t, root, "main.go", 3)
	write(t, root, "pkg/x.go", 4)

	var got *importer.Repo
	tile := New(t.TempDir(), noFolder, func(r *importer.Repo) { got = r })

	sum, err := tile.ImportFolder(context.Background(), "  "+root+"  ")
	if err != nil {
		t.Fatal(err)
	}
	if sum.FileCount != 2 || sum.TotalBytes != 7 || sum.Name != filepath.Base(root) {
		t.Errorf("summary = %+v", sum)
	}
	if got == nil || len(got.Files) != 2 {
		t.Errorf("onImport got %+v, want the repo with 2 files", got)
	}
}

func TestImportRejectsEmptyInput(t *testing.T) {
	tile := New(t.TempDir(), noFolder, nil)
	if _, err := tile.ImportFolder(context.Background(), " "); err == nil {
		t.Error("ImportFolder(\" \"): want error")
	}
	if _, err := tile.ImportURL(context.Background(), " ", ""); err == nil {
		t.Error("ImportURL(\" \"): want error")
	}
}

func TestOneImportAtATime(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", 1)

	started := make(chan struct{})
	release := make(chan struct{})
	tile := New(t.TempDir(), noFolder, nil)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = tile.run(func() (*importer.Repo, error) {
			close(started)
			<-release
			return &importer.Repo{Root: root}, nil
		})
	}()
	<-started
	if _, err := tile.ImportFolder(context.Background(), root); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Errorf("second import: err = %v, want already-running", err)
	}
	close(release)
	wg.Wait()
}

func TestCancelledImport(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tile := New(t.TempDir(), noFolder, func(*importer.Repo) { t.Error("onImport called for a cancelled import") })
	if _, err := tile.ImportFolder(ctx, root); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// TestNewImportReplacesCurrent checks the tile keeps the latest repository
// and lets go of it at shutdown. Deleting clones on Close is tested in the
// importer package.
func TestNewImportReplacesCurrent(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	write(t, first, "a.go", 1)
	write(t, second, "b.go", 1)

	var got []*importer.Repo
	tile := New(t.TempDir(), noFolder, func(r *importer.Repo) { got = append(got, r) })
	for _, folder := range []string{first, second} {
		if _, err := tile.ImportFolder(context.Background(), folder); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 || tile.current != got[1] {
		t.Fatalf("current repo is not the latest import")
	}
	if err := tile.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if tile.current != nil {
		t.Error("current repo kept after shutdown")
	}
	// Closing a folder import leaves the folder alone.
	for _, f := range []string{filepath.Join(first, "a.go"), filepath.Join(second, "b.go")} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("imported folder touched: %v", err)
		}
	}
}

func TestNewPrunesOldClones(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cache := t.TempDir()
	write(t, cache, cloneSubdir+"/old-123/file", 1)
	write(t, cache, "other-feature/keep", 1)

	New(cache, noFolder, nil)

	if entries, _ := os.ReadDir(filepath.Join(cache, cloneSubdir)); len(entries) != 0 {
		t.Errorf("old clones not pruned: %v", entries)
	}
	// Only the clone subfolder is the tile's: the rest of the cache stays.
	if _, err := os.Stat(filepath.Join(cache, "other-feature", "keep")); err != nil {
		t.Errorf("file outside the clone folder was removed: %v", err)
	}
}

func TestNewCreatesCloneFolder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	cache := filepath.Join(t.TempDir(), "Codeograph")
	New(cache, noFolder, nil)
	if info, err := os.Stat(filepath.Join(cache, cloneSubdir)); err != nil || !info.IsDir() {
		t.Errorf("clone folder not created: %v", err)
	}
}
