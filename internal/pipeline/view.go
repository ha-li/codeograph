package pipeline

import (
	"path"
	"sort"
	"strings"

	"github.com/ha-li/codeograph/internal/extract"
	"github.com/ha-li/codeograph/internal/importer"
	"github.com/ha-li/codeograph/internal/simplify"
)

const (
	// topN is how many packages and libraries an extract summary ranks.
	topN = 8
	// repoTopN is how many folders and file types a repository summary lists.
	repoTopN = 5
)

// Snapshot is everything the frontend shows about the current run. It is
// derived from the session's state each time, never stored.
type Snapshot struct {
	// Revision goes up with every change to the session, so the frontend
	// can ignore a snapshot older than one it already has.
	Revision uint64 `json:"revision"`
	// Repo is the imported repository; nil before an import.
	Repo *RepoSummary `json:"repo"`
	// Extract summarises the dependency graph; nil until extracted.
	Extract *ExtractSummary `json:"extract"`
	// Diagram is the simplified graph; nil until extracted.
	Diagram *Diagram `json:"diagram"`
	// Positions are where the user put boxes in the drawing, by component
	// ID. They are kept apart from the diagram, which a move does not
	// change, and may name boxes not in it at this detail level.
	Positions map[string]Position `json:"positions"`
}

// Count is a name with a number of files, such as a folder or a file type.
type Count struct {
	Name  string `json:"name"`
	Files int    `json:"files"`
}

// RepoSummary describes an imported repository. The file list stays in Go.
type RepoSummary struct {
	Name       string  `json:"name"`
	Source     string  `json:"source"`
	FileCount  int     `json:"fileCount"`
	TotalBytes int64   `json:"totalBytes"`
	TopFolders []Count `json:"topFolders"`
	FileTypes  []Count `json:"fileTypes"`
}

// Usage is a package or library and how many repository packages import it.
type Usage struct {
	Name     string           `json:"name"`
	Language extract.Language `json:"language"`
	UsedBy   int              `json:"usedBy"`
}

// LanguageCount is how many files of a language were read.
type LanguageCount struct {
	Language extract.Language `json:"language"`
	Files    int              `json:"files"`
}

// ExtractSummary describes an extracted dependency graph.
type ExtractSummary struct {
	// Packages is the number of packages or folders in the repository.
	Packages int `json:"packages"`
	// Dependencies is the number of import links between them.
	Dependencies int `json:"dependencies"`
	// Calls is the number of links from frontend code to the Go packages it
	// calls through Wails bindings.
	Calls int `json:"calls"`
	// Externals is the number of outside libraries used.
	Externals int             `json:"externals"`
	Languages []LanguageCount `json:"languages"`
	// MostUsed are the repository packages imported by the most others.
	MostUsed []Usage `json:"mostUsed"`
	// TopExternals are the libraries imported by the most packages.
	TopExternals []Usage `json:"topExternals"`
	// Skipped is the number of source files that could not be read.
	Skipped int `json:"skipped"`
}

// Component is a box in the diagram.
type Component struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Kind      simplify.Kind      `json:"kind"`
	Languages []extract.Language `json:"languages"`
	Packages  []string           `json:"packages"`
	Files     int                `json:"files"`
	// Main is set when the component holds a Go main package: a program.
	Main bool `json:"main"`
	// Tool is set for a program that supports the others, such as a build
	// script under cmd/.
	Tool bool `json:"tool"`
	// Doc is what the component's documentation says it does, or "".
	Doc string `json:"doc"`
	// Sources are its TypeScript and JavaScript files, for looking inside
	// it; empty for Go and external components.
	Sources []Source `json:"sources"`
	// Members are the names of the boxes the user merged into this one;
	// empty for a box they did not merge.
	Members []string `json:"members"`
}

// Position is a place in the drawing.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Source is a TypeScript or JavaScript file in a component.
type Source struct {
	// Path is relative to the repository root.
	Path string `json:"path"`
	// Imports are the paths of the repository files it imports.
	Imports []string `json:"imports"`
	// Calls are the IDs of the components it calls through Wails bindings.
	Calls []string `json:"calls"`
}

// Link says that one component uses another.
type Link struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Kind says how: by importing it, or by calling it from the frontend.
	Kind    extract.EdgeKind `json:"kind"`
	Imports int              `json:"imports"`
}

// Diagram is the simplified graph.
type Diagram struct {
	// Detail is the detail level asked for; 0 means automatic.
	Detail int `json:"detail"`
	// Depth is the detail level used.
	Depth           int         `json:"depth"`
	MaxDepth        int         `json:"maxDepth"`
	Components      []Component `json:"components"`
	Links           []Link      `json:"links"`
	RedundantLinks  int         `json:"redundantLinks"`
	HiddenExternals int         `json:"hiddenExternals"`
}

// summarizeRepo counts a repository's files by top-level folder and type.
func summarizeRepo(repo *importer.Repo) *RepoSummary {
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
		TopFolders: counts(folders, repoTopN),
		FileTypes:  counts(types, repoTopN),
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

// counts returns the n names with the most files.
func counts(byName map[string]int, n int) []Count {
	out := make([]Count, 0, len(byName))
	for name, files := range byName {
		out = append(out, Count{Name: name, Files: files})
	}
	return top(out, n, func(c Count) (int, string) { return c.Files, c.Name })
}

// summarizeGraph counts a graph's packages, links and libraries, and ranks
// them by how many repository packages import them.
func summarizeGraph(g *extract.Graph) *ExtractSummary {
	s := &ExtractSummary{Skipped: g.Skipped, Languages: []LanguageCount{}}

	byID := map[string]extract.Node{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
		if n.Kind == extract.KindExternal {
			s.Externals++
		} else {
			s.Packages++
		}
	}

	usedBy := map[string]int{}
	for _, e := range g.Edges {
		switch {
		case e.Kind == extract.EdgeCall:
			s.Calls++
		case byID[e.To].Kind == extract.KindPackage:
			s.Dependencies++
			usedBy[e.To]++
		default:
			usedBy[e.To]++
		}
	}

	internal, external := []Usage{}, []Usage{}
	for id, count := range usedBy {
		n := byID[id]
		u := Usage{Name: n.Name, Language: n.Language, UsedBy: count}
		if n.Kind == extract.KindExternal {
			external = append(external, u)
		} else {
			internal = append(internal, u)
		}
	}
	byUse := func(u Usage) (int, string) { return u.UsedBy, u.Name }
	s.MostUsed = top(internal, topN, byUse)
	s.TopExternals = top(external, topN, byUse)

	for lang, files := range g.Files {
		s.Languages = append(s.Languages, LanguageCount{Language: lang, Files: files})
	}
	s.Languages = top(s.Languages, len(s.Languages), func(l LanguageCount) (int, string) {
		return l.Files, string(l.Language)
	})
	return s
}

// viewDiagram converts a simplified diagram, built at the asked-for detail
// level, for the frontend. Lists are never nil, so the frontend gets [].
func viewDiagram(d *simplify.Diagram, detail int) *Diagram {
	out := &Diagram{
		Detail:          detail,
		Depth:           d.Depth,
		MaxDepth:        d.MaxDepth,
		RedundantLinks:  d.RedundantLinks,
		HiddenExternals: d.HiddenExternals,
		Components:      []Component{},
		Links:           []Link{},
	}
	for _, c := range d.Components {
		members := []string{}
		for _, m := range c.Members {
			members = append(members, m.Name)
		}
		out.Components = append(out.Components, Component{
			ID:        c.ID,
			Name:      c.Name,
			Kind:      c.Kind,
			Languages: nonNil(c.Languages),
			Packages:  nonNil(c.Packages),
			Files:     c.Files,
			Main:      c.Main,
			Tool:      c.Tool,
			Doc:       c.Doc,
			Sources:   viewSources(c.Sources),
			Members:   members,
		})
	}
	for _, l := range d.Links {
		out.Links = append(out.Links, Link(l))
	}
	return out
}

// viewSources converts a component's files, with lists that are never nil.
func viewSources(sources []simplify.Source) []Source {
	out := []Source{}
	for _, s := range sources {
		out = append(out, Source{Path: s.Path, Imports: nonNil(s.Imports), Calls: nonNil(s.Calls)})
	}
	return out
}

// top sorts xs by count, most first, then by name, and keeps the first n.
// It is the one ranking used for every list in a snapshot.
func top[T any](xs []T, n int, key func(T) (count int, name string)) []T {
	sort.Slice(xs, func(i, j int) bool {
		ci, ni := key(xs[i])
		cj, nj := key(xs[j])
		if ci != cj {
			return ci > cj
		}
		return ni < nj
	})
	if len(xs) > n {
		xs = xs[:n]
	}
	return xs
}

// nonNil returns an empty slice for nil.
func nonNil[T any](xs []T) []T {
	if xs == nil {
		return []T{}
	}
	return xs
}
