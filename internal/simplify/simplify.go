// Package simplify turns a raw dependency graph into a diagram a person can
// read: packages are collapsed into components by folder, each component is
// classified, and minor libraries and redundant links are hidden.
package simplify

import (
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/ha-li/codeograph/internal/extract"
)

// Kind is the role a component plays in the architecture.
type Kind string

const (
	// KindEntry is where the program starts: a Go main package, or a
	// component nothing imports that imports others.
	KindEntry Kind = "entry"
	// KindLibrary is a component of the repository that two or more others
	// use.
	KindLibrary Kind = "library"
	// KindModule is any other component of the repository.
	KindModule Kind = "module"
	// KindExternal is a library from outside the repository.
	KindExternal Kind = "external"
)

const (
	// DefaultMaxComponents is how many repository components the automatic
	// detail level allows at most.
	DefaultMaxComponents = 12
	// DefaultMaxExternals is how many external libraries are kept.
	DefaultMaxExternals = 8
	// maxDepth bounds the detail level.
	maxDepth = 6
	// rootID is the component for code at the repository root.
	rootID = "c:."
)

// wrapperDirs are folder names that organise code without naming a part of
// it, such as internal/ in internal/importer. They are left out of
// component names unless nothing else is left.
const wrapperDirs = "internal pkg src lib cmd packages"

// Options controls simplification.
type Options struct {
	// Depth is the detail level: how many folder levels name a component.
	// Zero picks the deepest level with at most MaxComponents components.
	Depth int
	// MaxComponents bounds the automatic detail level.
	MaxComponents int
	// MaxExternals is how many external libraries are kept, the most used
	// first. Negative hides them all.
	MaxExternals int
}

// WithDefaults returns o with zero values replaced by defaults.
func (o Options) WithDefaults() Options {
	if o.MaxComponents == 0 {
		o.MaxComponents = DefaultMaxComponents
	}
	if o.MaxExternals == 0 {
		o.MaxExternals = DefaultMaxExternals
	}
	return o
}

// Component is a box in the diagram: a group of packages, or an external
// library.
type Component struct {
	ID   string
	Name string
	Kind Kind
	// Languages are the languages of the component's packages, sorted.
	Languages []extract.Language
	// Packages are the names of the packages in the component, sorted.
	Packages []string
	// Files is how many of the repository's files are in the component.
	Files int
}

// Link says that one component uses another.
type Link struct {
	From, To string
	// Imports is how many import statements make up the link.
	Imports int
}

// Diagram is the simplified graph.
type Diagram struct {
	// Depth is the detail level used.
	Depth int
	// MaxDepth is the most detailed level that changes the diagram.
	MaxDepth int
	// Components are sorted: entries, modules, libraries, externals, then
	// by name.
	Components []Component
	// Links are sorted by From, then To.
	Links []Link
	// RedundantLinks is how many links were hidden because a longer path
	// already connects the same components.
	RedundantLinks int
	// HiddenExternals is how many external libraries were left out.
	HiddenExternals int
}

// Simplify builds a diagram from g.
func Simplify(g *extract.Graph, opts Options) *Diagram {
	opts = opts.WithDefaults()
	wrappers := map[string]bool{}
	for _, w := range strings.Fields(wrapperDirs) {
		wrappers[w] = true
	}

	maxD := 1
	for _, n := range g.Nodes {
		if n.Kind == extract.KindPackage {
			maxD = max(maxD, len(meaningful(n.Dir, wrappers)))
		}
	}
	maxD = min(maxD, maxDepth)

	depth := opts.Depth
	if depth <= 0 {
		depth = autoDepth(g, wrappers, maxD, opts.MaxComponents)
	}
	depth = min(depth, maxD)

	d := collapse(g, wrappers, depth)
	d.MaxDepth = maxD
	d.HiddenExternals = keepTopExternals(d, opts.MaxExternals)
	classify(d) // before reduce, so every direct user counts
	d.RedundantLinks = reduce(d)
	sortComponents(d.Components)
	return d
}

// meaningful returns the folders of dir that name parts of the code: all
// but wrapper folders, though the last folder is always kept.
func meaningful(dir string, wrappers map[string]bool) []string {
	if dir == "." || dir == "" {
		return nil
	}
	parts := strings.Split(dir, "/")
	var out []string
	for i, p := range parts {
		if !wrappers[p] || i == len(parts)-1 {
			out = append(out, p)
		}
	}
	return out
}

// componentKey returns the ID and name of the component that holds the
// package in folder dir at the given depth.
func componentKey(n extract.Node, wrappers map[string]bool, depth int) (id, name string) {
	parts := meaningful(n.Dir, wrappers)
	if len(parts) == 0 {
		return rootID, n.Name
	}
	key := path.Join(parts[:min(depth, len(parts))]...)
	return "c:" + key, key
}

// autoDepth picks the deepest level with at most limit repository
// components, and at least level 1.
func autoDepth(g *extract.Graph, wrappers map[string]bool, maxD, limit int) int {
	best := 1
	for depth := 1; depth <= maxD; depth++ {
		ids := map[string]bool{}
		for _, n := range g.Nodes {
			if n.Kind == extract.KindPackage {
				id, _ := componentKey(n, wrappers, depth)
				ids[id] = true
			}
		}
		if len(ids) > limit {
			break
		}
		best = depth
	}
	return best
}

// collapse groups g's packages into components at depth and merges their
// edges into links.
func collapse(g *extract.Graph, wrappers map[string]bool, depth int) *Diagram {
	comps := map[string]*Component{}
	langs := map[string]map[extract.Language]bool{}
	of := map[string]string{} // node ID -> component ID

	for _, n := range g.Nodes {
		id, name := n.ID, n.Name
		kind := KindExternal
		if n.Kind == extract.KindPackage {
			id, name = componentKey(n, wrappers, depth)
			kind = KindModule
		}
		of[n.ID] = id
		c, ok := comps[id]
		if !ok {
			c = &Component{ID: id, Name: name, Kind: kind}
			comps[id] = c
			langs[id] = map[extract.Language]bool{}
		}
		langs[id][n.Language] = true
		c.Files += n.Files
		if n.Kind == extract.KindPackage {
			c.Packages = append(c.Packages, n.Name)
			if n.Main {
				c.Kind = KindEntry
			}
		}
	}

	links := map[[2]string]int{}
	for _, e := range g.Edges {
		from, to := of[e.From], of[e.To]
		if from != "" && to != "" && from != to {
			links[[2]string{from, to}] += e.Imports
		}
	}

	d := &Diagram{Depth: depth}
	for id, c := range comps {
		for l := range langs[id] {
			c.Languages = append(c.Languages, l)
		}
		slices.Sort(c.Languages)
		slices.Sort(c.Packages)
		c.Packages = slices.Compact(c.Packages)
		d.Components = append(d.Components, *c)
	}
	for k, imports := range links {
		d.Links = append(d.Links, Link{From: k[0], To: k[1], Imports: imports})
	}
	sortLinks(d.Links)
	return d
}

// keepTopExternals keeps the limit external libraries used by the most
// components, and returns how many it removed.
func keepTopExternals(d *Diagram, limit int) int {
	users := map[string]int{}
	for _, l := range d.Links {
		users[l.To]++
	}
	var externals []Component
	for _, c := range d.Components {
		if c.Kind == KindExternal {
			externals = append(externals, c)
		}
	}
	sort.Slice(externals, func(i, j int) bool {
		a, b := externals[i], externals[j]
		if users[a.ID] != users[b.ID] {
			return users[a.ID] > users[b.ID]
		}
		return a.Name < b.Name
	})
	limit = max(limit, 0)
	if len(externals) <= limit {
		return 0
	}
	drop := map[string]bool{}
	for _, c := range externals[limit:] {
		drop[c.ID] = true
	}
	d.Components = filter(d.Components, func(c Component) bool { return !drop[c.ID] })
	d.Links = filter(d.Links, func(l Link) bool { return !drop[l.To] && !drop[l.From] })
	return len(drop)
}

// reduce removes links between repository components that a longer path
// already implies: A→C goes if A→B→C exists. Links are checked one at a
// time against what is left, so components stay connected even when they
// import each other in a cycle. Links to external libraries are kept: they
// show what each component uses directly. It returns how many it removed.
func reduce(d *Diagram) int {
	external := map[string]bool{}
	for _, c := range d.Components {
		if c.Kind == KindExternal {
			external[c.ID] = true
		}
	}
	out := map[string]map[string]bool{}
	for _, l := range d.Links {
		if !external[l.To] {
			if out[l.From] == nil {
				out[l.From] = map[string]bool{}
			}
			out[l.From][l.To] = true
		}
	}

	removed := 0
	kept := d.Links[:0]
	for _, l := range d.Links {
		if !external[l.To] && reachableWithout(out, l.From, l.To) {
			delete(out[l.From], l.To)
			removed++
			continue
		}
		kept = append(kept, l)
	}
	d.Links = kept
	return removed
}

// reachableWithout reports whether to can be reached from from without
// using the direct link between them.
func reachableWithout(out map[string]map[string]bool, from, to string) bool {
	seen := map[string]bool{from: true}
	var stack []string
	for next := range out[from] {
		if next != to {
			stack = append(stack, next)
		}
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == to {
			return true
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		for next := range out[n] {
			stack = append(stack, next)
		}
	}
	return false
}

// classify marks entries and shared libraries among the repository
// components, from their direct links.
func classify(d *Diagram) {
	external := map[string]bool{}
	for _, c := range d.Components {
		if c.Kind == KindExternal {
			external[c.ID] = true
		}
	}
	users := map[string]int{}
	usesInternal := map[string]bool{}
	for _, l := range d.Links {
		if !external[l.To] {
			users[l.To]++
			usesInternal[l.From] = true
		}
	}
	for i := range d.Components {
		c := &d.Components[i]
		switch {
		case c.Kind != KindModule:
		case users[c.ID] == 0 && usesInternal[c.ID]:
			c.Kind = KindEntry
		case users[c.ID] >= 2:
			c.Kind = KindLibrary
		}
	}
}

// kindOrder is the order components are listed in.
func kindOrder(k Kind) int {
	switch k {
	case KindEntry:
		return 0
	case KindModule:
		return 1
	case KindLibrary:
		return 2
	}
	return 3
}

func sortComponents(cs []Component) {
	sort.Slice(cs, func(i, j int) bool {
		if a, b := kindOrder(cs[i].Kind), kindOrder(cs[j].Kind); a != b {
			return a < b
		}
		return cs[i].Name < cs[j].Name
	})
}

func sortLinks(ls []Link) {
	sort.Slice(ls, func(i, j int) bool {
		if ls[i].From != ls[j].From {
			return ls[i].From < ls[j].From
		}
		return ls[i].To < ls[j].To
	})
}

func filter[T any](xs []T, keep func(T) bool) []T {
	return slices.DeleteFunc(xs, func(x T) bool { return !keep(x) })
}
