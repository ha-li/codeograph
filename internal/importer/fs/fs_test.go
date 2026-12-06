package fs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ha-li/codeograph/internal/importer"
)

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

func paths(repo *importer.Repo) []string {
	out := make([]string, len(repo.Files))
	for i, f := range repo.Files {
		out[i] = f.Path
	}
	return out
}

func TestImportListsFilesAndSkipsDirs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "main.go", "package main")
	write(t, root, "internal/a/a.go", "package a")
	write(t, root, "node_modules/x/index.js", "x")
	write(t, root, ".git/HEAD", "ref")
	write(t, root, "vendor/lib/lib.go", "package lib")
	outside := t.TempDir()
	write(t, outside, "secret.txt", "secret")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}

	repo, err := Import(context.Background(), root, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"internal/a/a.go", "main.go"}
	if got := paths(repo); !reflect.DeepEqual(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	if repo.Files[1].Size != int64(len("package main")) {
		t.Errorf("size = %d", repo.Files[1].Size)
	}
	if repo.Name != filepath.Base(root) || !filepath.IsAbs(repo.Root) {
		t.Errorf("name/root = %q / %q", repo.Name, repo.Root)
	}
}

func TestImportCustomSkipDirs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "node_modules/x.js", "x")
	write(t, root, "gen/out.go", "x")

	repo, err := Import(context.Background(), root, importer.Options{SkipDirs: []string{"gen"}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := paths(repo), []string{"node_modules/x.js"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

func TestImportMaxFiles(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		write(t, root, n, n)
	}
	_, err := Import(context.Background(), root, importer.Options{MaxFiles: 2})
	if !errors.Is(err, importer.ErrTooManyFiles) {
		t.Fatalf("err = %v, want ErrTooManyFiles", err)
	}
}

func TestImportRejectsFileAndMissing(t *testing.T) {
	root := t.TempDir()
	write(t, root, "f.txt", "x")
	if _, err := Import(context.Background(), filepath.Join(root, "f.txt"), importer.Options{}); err == nil {
		t.Error("importing a file: want error")
	}
	if _, err := Import(context.Background(), filepath.Join(root, "missing"), importer.Options{}); err == nil {
		t.Error("importing a missing folder: want error")
	}
}

func TestImportCancelled(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Import(ctx, root, importer.Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
