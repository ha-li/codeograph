package importer

// DefaultMaxFiles caps how many files one import may list.
const DefaultMaxFiles = 20000

// DefaultSkipDirs returns the folder names never descended into by default:
// version-control data, dependency caches and common build output. Each call
// returns a new slice, so callers may change it.
func DefaultSkipDirs() []string {
	return []string{
		".git", ".hg", ".svn", "bin",
		"node_modules", "vendor", "bower_components",
		".venv", "venv", "__pycache__",
		"dist", "target", ".next", ".nuxt", ".gradle", ".idea",
	}
}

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

// CloneOptions control a URL import's clone.
type CloneOptions struct {
	// Branch to check out; empty means the remote's default branch.
	Branch string
}
