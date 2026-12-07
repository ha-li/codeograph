// Package tile is the import stage's Wails service: the methods the
// frontend calls to import a repository from a folder or a URL.
//
// The import logic lives in importer.Importer; the tile adds what the UI
// needs: the folder picker, one import at a time, keeping the current
// repository, and a summary for display.
//
// It has no Wails dependency. Wails passes each call a context that is
// cancelled when the frontend cancels the call, and the app supplies the
// folder picker and a callback for finished imports.
package tile

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/ha-li/codeograph/internal/importer"
)

// topN is how many folders and file types a summary lists.
const topN = 5

// cloneSubdir is the folder inside the cache folder that holds clones.
const cloneSubdir = "repos"

// Count is a name with a number of files, such as a folder or a file type.
type Count struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
}

// RepoSummary describes an imported repository for display. The full file
// list stays in Go.
type RepoSummary struct {
	Name       string  `json:"name"`
	Source     string  `json:"source"`
	FileCount  int     `json:"fileCount"`
	TotalBytes int64   `json:"totalBytes"`
	TopFolders []Count `json:"topFolders"`
	FileTypes  []Count `json:"fileTypes"`
}

// ImportTile keeps one current repository. A new import replaces it, and
// the replaced repository is closed, which deletes it if it was cloned.
type ImportTile struct {
	imp *importer.Importer

	chooseFolder func() (string, error)
	onImport     func(*importer.Repo)

	// running is held for the whole of an import, so only one runs at a time.
	running sync.Mutex
	// mu guards current.
	mu      sync.Mutex
	current *importer.Repo
}

// New returns an ImportTile that keeps its clones in a subfolder of
// cacheDir, the app's folder for data it can recreate. chooseFolder opens a
// folder picker and returns the chosen path, or "" if cancelled. onImport
// receives each repository after it is imported; the tile owns it and
// closes it when it is replaced or the app exits.
//
// Clones left by an earlier run are deleted.
func New(cacheDir string, chooseFolder func() (string, error), onImport func(*importer.Repo)) *ImportTile {
	imp := importer.New(filepath.Join(cacheDir, cloneSubdir), importer.Options{})
	// Best effort: a leftover clone is only wasted disk space.
	_ = imp.Prune()
	return &ImportTile{imp: imp, chooseFolder: chooseFolder, onImport: onImport}
}

// ChooseFolder opens the folder picker and returns the chosen path, or ""
// if the user cancelled.
func (t *ImportTile) ChooseFolder() (string, error) {
	return t.chooseFolder()
}

// ImportFolder imports the repository in a local folder.
func (t *ImportTile) ImportFolder(ctx context.Context, folder string) (*RepoSummary, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return nil, errors.New("choose a folder to import")
	}
	return t.run(func() (*importer.Repo, error) {
		return t.imp.ImportFolder(ctx, folder)
	})
}

// ImportURL clones the repository at rawURL, optionally at a branch, and
// imports it.
func (t *ImportTile) ImportURL(ctx context.Context, rawURL, branch string) (*RepoSummary, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("enter a repository URL")
	}
	opts := importer.CloneOptions{Branch: strings.TrimSpace(branch)}
	return t.run(func() (*importer.Repo, error) {
		return t.imp.ImportURL(ctx, rawURL, opts)
	})
}

// run performs one import, makes it the current repository and summarises it.
func (t *ImportTile) run(do func() (*importer.Repo, error)) (*RepoSummary, error) {
	if !t.running.TryLock() {
		return nil, errors.New("an import is already running")
	}
	defer t.running.Unlock()

	repo, err := do()
	if err != nil {
		return nil, err
	}

	t.mu.Lock()
	previous := t.current
	t.current = repo
	t.mu.Unlock()

	// Hand the new repository on before closing the old one, so whoever
	// borrows it never holds a closed repository while idle.
	if t.onImport != nil {
		t.onImport(repo)
	}
	// Best effort: a leftover clone is only wasted disk space, and New
	// prunes it on the next start.
	_ = previous.Close()

	return Summarize(repo), nil
}

// Summarize counts a repository's files by top-level folder and file type.
func Summarize(repo *importer.Repo) *RepoSummary {
	folders := map[string]int{}
	types := map[string]int{}
	var total int64
	for _, f := range repo.Files {
		total += f.Size
		if dir, _, ok := strings.Cut(f.Path, "/"); ok {
			folders[dir]++
		}
		types[fileType(f.Path)]++
	}
	return &RepoSummary{
		Name:       repo.Name,
		Source:     repo.Source,
		FileCount:  len(repo.Files),
		TotalBytes: total,
		TopFolders: top(folders, topN),
		FileTypes:  top(types, topN),
	}
}

// fileType names a file's type by its extension, such as ".go", or by its
// name when it has none, such as "Makefile".
func fileType(p string) string {
	base := path.Base(p)
	if ext := strings.ToLower(path.Ext(base)); ext != "" && ext != base {
		return ext
	}
	return base
}

// top returns the n names with the most files, most first, ties by name.
func top(counts map[string]int, n int) []Count {
	out := make([]Count, 0, len(counts))
	for name, files := range counts {
		out = append(out, Count{Name: name, Files: files})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Files != out[j].Files {
			return out[i].Files > out[j].Files
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ServiceShutdown closes the current repository, deleting it if it was
// cloned. Wails calls it when the app exits, and keeps it out of the
// frontend bindings.
func (t *ImportTile) ServiceShutdown() error {
	t.mu.Lock()
	current := t.current
	t.current = nil
	t.mu.Unlock()
	return current.Close()
}
