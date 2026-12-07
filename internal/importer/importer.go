// Package importer brings a repository into the app so it can be analysed:
// from a folder on disk, or by cloning a URL. Importer is the entry point.
//
// The code being imported is untrusted. The importer reads its files but
// never runs them: no builds, no package installs, no git hooks.
package importer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ha-li/codeograph/internal/importer/git"
)

// ErrTooManyFiles is returned when a repository has more files than
// Options.MaxFiles allows.
var ErrTooManyFiles = errors.New("repository has too many files")

// ErrGitUnavailable is returned by ImportURL when git is not installed.
var ErrGitUnavailable = errors.New("importing from a URL needs git")

// cloner is the part of git.Client the Importer uses. Tests replace it.
type cloner interface {
	Clone(ctx context.Context, rawURL string, opts git.CloneOptions) (string, error)
	Remove(dir string) error
	Prune() error
}

// Importer imports repositories. It holds only settings: each import
// returns a Repo that the caller owns and closes.
type Importer struct {
	git    cloner
	gitErr error // why git is unavailable, if it is
	opts   Options
}

// New returns an Importer that clones into cloneDir, a folder it owns.
// If git is not installed, folder imports still work and URL imports
// return ErrGitUnavailable.
func New(cloneDir string, opts Options) *Importer {
	imp := &Importer{opts: opts.WithDefaults()}
	client, err := git.NewClient(cloneDir)
	if err != nil {
		imp.gitErr = err
	} else {
		imp.git = client
	}
	return imp
}

// ImportFolder imports the repository in a local folder. Surrounding
// spaces are ignored. Closing the returned Repo leaves the folder alone.
func (imp *Importer) ImportFolder(ctx context.Context, folder string) (*Repo, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return nil, errors.New("choose a folder to import")
	}
	return scan(ctx, folder, imp.opts)
}

// ImportURL clones the repository at rawURL and imports the clone.
// Surrounding spaces in the URL and branch are ignored. Closing the returned
// Repo deletes the clone.
func (imp *Importer) ImportURL(ctx context.Context, rawURL string, opts CloneOptions) (*Repo, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("enter a repository URL")
	}
	if imp.git == nil {
		return nil, fmt.Errorf("%w: %v", ErrGitUnavailable, imp.gitErr)
	}

	dir, err := imp.git.Clone(ctx, rawURL, git.CloneOptions{Branch: strings.TrimSpace(opts.Branch)})
	if err != nil {
		return nil, err
	}
	remove := func() error { return imp.git.Remove(dir) }

	scanned, err := scan(ctx, dir, imp.opts)
	if err != nil {
		_ = remove()
		return nil, err
	}
	return NewRepo(git.RepoName(rawURL), scanned.Root, git.Redact(rawURL), scanned.Files, remove), nil
}

// Prune deletes every clone in the clone folder, such as those left by an
// earlier run. Only call it when no Repo from a URL import is open.
func (imp *Importer) Prune() error {
	if imp.git == nil {
		return nil
	}
	return imp.git.Prune()
}
