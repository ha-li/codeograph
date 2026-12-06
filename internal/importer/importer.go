// Package importer brings a repository into the app so it can be analysed.
//
// The code being imported is untrusted. Importers read its files but never
// run them: no builds, no package installs, no git hooks.
//
// The subpackages hold the sources: fs imports a folder already on disk, and
// git clones a remote repository and then imports the clone.
package importer

import "errors"

// File is one file in an imported repository.
type File struct {
	// Path is relative to the repository root, with forward slashes.
	Path string
	Size int64
}

// Repo is the result of an import.
type Repo struct {
	// Name is a short display name, such as the folder or repository name.
	Name string
	// Root is the absolute path of the files on disk.
	Root string
	// Source is where the repository came from: a folder path or a clone URL.
	Source string
	// Files lists the regular files found, in lexical order.
	Files []File
}

// DefaultMaxFiles caps how many files one import may list.
const DefaultMaxFiles = 20000

// DefaultSkipDirs returns the folder names never descended into by default:
// version-control data, dependency caches and common build output. Each call
// returns a new slice, so callers may change it.
func DefaultSkipDirs() []string {
	return []string{
		".git", ".hg", ".svn",
		"node_modules", "vendor", "bower_components",
		".venv", "venv", "__pycache__",
		"dist", "target", ".next", ".nuxt", ".gradle", ".idea",
	}
}

// ErrTooManyFiles is returned when a repository has more files than
// Options.MaxFiles allows.
var ErrTooManyFiles = errors.New("repository has too many files")

// Options control what an import collects.
type Options struct {
	// MaxFiles caps the files listed; zero means DefaultMaxFiles.
	MaxFiles int
	// SkipDirs are folder names to skip; nil means DefaultSkipDirs().
	SkipDirs []string
}

// WithDefaults returns o with its zero fields filled in.
func (o Options) WithDefaults() Options {
	if o.MaxFiles <= 0 {
		o.MaxFiles = DefaultMaxFiles
	}
	if o.SkipDirs == nil {
		o.SkipDirs = DefaultSkipDirs()
	}
	return o
}
