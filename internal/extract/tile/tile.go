// Package tile is the extract stage's Wails service: the method the frontend
// calls to extract the imported repository's dependency graph.
//
// It has no Wails dependency. Wails passes each call a context that is
// cancelled when the frontend cancels the call.
package tile

import (
	"context"
	"errors"
	"sort"
	"sync"

	"github.com/ha-li/codeograph/internal/extract"
	"github.com/ha-li/codeograph/internal/importer"
)

// topN is how many entries each list in a summary holds.
const topN = 8

// Usage is a package or library and how many repository packages import it.
type Usage struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	UsedBy   int    `json:"usedBy"`
}

// LanguageCount is how many files of a language were read.
type LanguageCount struct {
	Language string `json:"language"`
	Files    int    `json:"files"`
}

// Summary describes an extracted graph for display.
type Summary struct {
	// Packages is the number of packages or folders in the repository.
	Packages int `json:"packages"`
	// Dependencies is the number of import links between them.
	Dependencies int `json:"dependencies"`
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

// ExtractTile extracts the current repository, which the import stage
// hands it.
type ExtractTile struct {
	// running is held for the whole of an extraction, so only one runs at a
	// time.
	running sync.Mutex
	// mu guards repo.
	mu   sync.Mutex
	repo *importer.Repo
	// onExtract receives each new graph, and nil when the repository
	// changes and the last graph no longer applies.
	onExtract func(*extract.Graph)
}

// New returns an ExtractTile and the function that gives it the current
// repository. The function is separate, not a method, because Wails exposes
// every exported method to the frontend, and only the import stage should
// set the repository.
//
// The repository is borrowed: its owner may close it after handing over a
// newer one. onExtract, if not nil, receives each graph extracted, and nil
// when a new repository makes the last graph out of date.
func New(onExtract func(*extract.Graph)) (*ExtractTile, func(*importer.Repo)) {
	t := &ExtractTile{onExtract: onExtract}
	return t, t.setRepo
}

func (t *ExtractTile) setRepo(repo *importer.Repo) {
	t.mu.Lock()
	t.repo = repo
	t.mu.Unlock()
	if t.onExtract != nil {
		t.onExtract(nil)
	}
}

// Extract builds the dependency graph of the current repository and
// summarises it.
func (t *ExtractTile) Extract(ctx context.Context) (*Summary, error) {
	if !t.running.TryLock() {
		return nil, errors.New("an extraction is already running")
	}
	defer t.running.Unlock()

	t.mu.Lock()
	repo := t.repo
	t.mu.Unlock()
	if repo == nil {
		return nil, errors.New("import a repository first")
	}

	g, err := extract.Extract(ctx, repo)
	if err != nil {
		return nil, err
	}

	// A new import during the extraction makes this graph out of date.
	t.mu.Lock()
	changed := t.repo != repo
	t.mu.Unlock()
	if changed {
		return nil, errors.New("the repository changed during extraction; extract again")
	}
	if t.onExtract != nil {
		t.onExtract(g)
	}
	return Summarize(g), nil
}

// Summarize counts a graph's packages, links and libraries, and ranks them by
// how many repository packages import them.
func Summarize(g *extract.Graph) *Summary {
	s := &Summary{Skipped: g.Skipped}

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
		usedBy[e.To]++
		if byID[e.To].Kind == extract.KindPackage {
			s.Dependencies++
		}
	}

	var internal, external []Usage
	for id, count := range usedBy {
		n := byID[id]
		u := Usage{Name: n.Name, Language: string(n.Language), UsedBy: count}
		if n.Kind == extract.KindExternal {
			external = append(external, u)
		} else {
			internal = append(internal, u)
		}
	}
	s.MostUsed = rank(internal)
	s.TopExternals = rank(external)

	for lang, files := range g.Files {
		s.Languages = append(s.Languages, LanguageCount{Language: string(lang), Files: files})
	}
	sort.Slice(s.Languages, func(i, j int) bool {
		if s.Languages[i].Files != s.Languages[j].Files {
			return s.Languages[i].Files > s.Languages[j].Files
		}
		return s.Languages[i].Language < s.Languages[j].Language
	})
	return s
}

// rank sorts by most used, ties by name, and keeps the first topN.
func rank(us []Usage) []Usage {
	sort.Slice(us, func(i, j int) bool {
		if us[i].UsedBy != us[j].UsedBy {
			return us[i].UsedBy > us[j].UsedBy
		}
		return us[i].Name < us[j].Name
	})
	if len(us) > topN {
		us = us[:topN]
	}
	return us
}
