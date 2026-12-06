// Package fs imports a repository from a folder on the local file system.
package fs

import (
	"context"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"

	"github.com/ha-li/codeograph/internal/importer"
)

// Import lists the files under root. It skips the folders named in
// opts.SkipDirs and anything that is not a regular file, so symlinks are
// never followed out of the folder. Entries it cannot read are left out.
func Import(ctx context.Context, root string, opts importer.Options) (*importer.Repo, error) {
	opts = opts.WithDefaults()

	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", root, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", abs, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a folder", abs)
	}

	skip := make(map[string]bool, len(opts.SkipDirs))
	for _, name := range opts.SkipDirs {
		skip[name] = true
	}

	var files []importer.File
	err = filepath.WalkDir(abs, func(path string, d iofs.DirEntry, err error) error {
		if err != nil {
			if path == abs {
				return err
			}
			return nil // unreadable entry: leave it out
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == abs {
			return nil
		}
		if d.IsDir() {
			if skip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if len(files) >= opts.MaxFiles {
			return fmt.Errorf("%w: more than %d", importer.ErrTooManyFiles, opts.MaxFiles)
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return err
		}
		files = append(files, importer.File{Path: filepath.ToSlash(rel), Size: fi.Size()})
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &importer.Repo{
		Name:   filepath.Base(abs),
		Root:   abs,
		Source: abs,
		Files:  files,
	}, nil
}
