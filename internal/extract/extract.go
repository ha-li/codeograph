// Package extract reads an imported repository's structure from its files:
// which packages it has and which import which. The result is a raw
// dependency graph for the later stages to simplify and draw.
//
// It only reads files. It never builds the code, runs it, or downloads its
// dependencies, because the repository is untrusted.
package extract

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ha-li/codeograph/internal/importer"
)

// maxFileSize is the largest source file read. Bigger files are almost
// always generated or bundled code.
const maxFileSize = 1 << 20

// Extract builds the dependency graph of repo from its Go and
// TypeScript/JavaScript files. Files it cannot read or parse are counted in
// Graph.Skipped rather than failing the whole extraction.
func Extract(ctx context.Context, repo *importer.Repo) (*Graph, error) {
	if repo == nil {
		return nil, fmt.Errorf("no repository to extract")
	}
	b := newBuilder()
	if err := extractGo(ctx, repo, b); err != nil {
		return nil, err
	}
	if err := extractTS(ctx, repo, b); err != nil {
		return nil, err
	}
	b.linkBindings()
	return b.graph(), nil
}

// readSource reads a repository file. It refuses anything that is not a
// regular file or is larger than maxFileSize.
func readSource(repo *importer.Repo, f importer.File) ([]byte, error) {
	if f.Size > maxFileSize {
		return nil, fmt.Errorf("%s: larger than %d bytes", f.Path, maxFileSize)
	}
	file, err := os.Open(filepath.Join(repo.Root, filepath.FromSlash(f.Path)))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	// Check the opened file itself, so a file swapped for a symlink or a
	// device after the import is not read.
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", f.Path)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s: larger than %d bytes", f.Path, maxFileSize)
	}
	return data, nil
}
