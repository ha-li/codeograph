package importer

import "sync"

// File is one file in an imported repository.
type File struct {
	// Path is relative to the repository root, with forward slashes.
	Path string
	Size int64
}

// Repo is the result of an import. Call Close when done with it.
type Repo struct {
	// Name is a short display name, such as the folder or repository name.
	Name string
	// Root is the absolute path of the files on disk.
	Root string
	// Source is where the repository came from: a folder path or a clone URL.
	Source string
	// Files lists the regular files found, in lexical order.
	Files []File

	// cleanup deletes what the import created, such as a clone; nil for a
	// local folder, which is never deleted.
	cleanup   func() error
	closeOnce sync.Once
	closeErr  error
}

// NewRepo returns a Repo for files already on disk under root. Close calls
// cleanup, if it is not nil, once.
func NewRepo(name, root, source string, files []File, cleanup func() error) *Repo {
	return &Repo{Name: name, Root: root, Source: source, Files: files, cleanup: cleanup}
}

// Close releases the repository: a clone is deleted, a local folder is left
// alone. It is safe to call more than once, and on a nil Repo.
func (r *Repo) Close() error {
	if r == nil {
		return nil
	}
	r.closeOnce.Do(func() {
		if r.cleanup != nil {
			r.closeErr = r.cleanup()
		}
	})
	return r.closeErr
}
