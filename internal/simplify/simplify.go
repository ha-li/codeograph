// Package simplify turns a raw dependency graph into a diagram a person can
// read: packages are collapsed into components by folder, each component is
// classified, and minor libraries and redundant links are hidden.
package simplify

import (
	"errors"
	"fmt"
	"path"
	"regexp"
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

// pageDirs are folder names that hold a frontend's pages, one subfolder
// each, as in src/pages/settings. Each page is its own component at any
// detail level, so the diagram shows which page uses which part of the
// backend.
const pageDirs = "pages routes views screens"

// folders says how folder names are read when naming components.
type folders struct {
	// wrappers organise code without naming a part of it (wrapperDirs).
	wrappers map[string]bool
	// pages hold a frontend's pages (pageDirs).
	pages map[string]bool
}

func newFolders() folders {
	f := folders{wrappers: map[string]bool{}, pages: map[string]bool{}}
	for _, w := range strings.Fields(wrapperDirs) {
		f.wrappers[w] = true
	}
	for _, p := range strings.Fields(pageDirs) {
		f.pages[p] = true
	}
	return f
}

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
	// Merges are groups of component IDs the user joined into one
	// component each. Members missing at this detail level are skipped; a
	// group with fewer than two left merges nothing.
	Merges [][]string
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
	// Main is set when the component holds a Go main package: a program.
	Main bool
	// Tool is set for a program that supports the others, such as a build
	// script: its main packages are all under a cmd/ folder while another
	// program lives outside one. Its links do not make a component shared.
	Tool bool
	// Doc describes the component: the documentation of its top-most
	// documented package, or "" if none has any.
	Doc string
	// Sources are its TypeScript and JavaScript files, sorted by path, for
	// looking inside it.
	Sources []Source
	// Members are the components merged into this one, sorted by name;
	// empty unless the user merged it.
	Members []Member
}

// Member is a component merged into another.
type Member struct {
	ID, Name string
}

// Source is a TypeScript or JavaScript file in a component.
type Source struct {
	// Path is the file's path relative to the repository root.
	Path string
	// Imports are the paths of the repository files it imports, sorted.
	Imports []string
	// Calls are the IDs of the components it calls through Wails bindings,
	// sorted.
	Calls []string
}

// Link says that one component uses another.
type Link struct {
	From, To string
	// Kind says how: by importing it, or by calling it from the frontend.
	Kind extract.EdgeKind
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
	// Links are sorted by From, then To, then Kind.
	Links []Link
	// RedundantLinks is how many import links were hidden because a longer
	// path of imports already connects the same components.
	RedundantLinks int
	// HiddenExternals is how many external libraries were left out.
	HiddenExternals int
}

// Simplify builds a diagram from g.
func Simplify(g *extract.Graph, opts Options) *Diagram {
	opts = opts.WithDefaults()
	f := newFolders()

	maxD := 1
	for _, n := range g.Nodes {
		if n.Kind == extract.KindPackage {
			maxD = max(maxD, len(meaningful(n.Dir, f.wrappers)))
		}
	}
	maxD = min(maxD, maxDepth)

	depth := opts.Depth
	if depth <= 0 {
		depth = autoDepth(g, f, maxD, opts.MaxComponents)
	}
	depth = min(depth, maxD)

	d := collapse(g, f, depth)
	d.MaxDepth = maxD
	// Before anything is ranked or classified, so a merged component counts
	// as one: its links, its users and its role.
	merge(d, opts.Merges)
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
// package in folder dir at the given depth. A TypeScript folder in a page
// is grouped at least down to the page: frontend/pages/settings. Frontend
// components are named by their last folder ("settings"), as their pages
// are known; Go components by their path ("app/version").
func componentKey(n extract.Node, f folders, depth int) (id, name string) {
	parts := meaningful(n.Dir, f.wrappers)
	if len(parts) == 0 {
		return rootID, n.Name
	}
	keep := min(depth, len(parts))
	if n.Language == extract.LangTypeScript {
		if i := slices.IndexFunc(parts, func(p string) bool { return f.pages[p] }); i >= 0 {
			keep = max(keep, min(i+2, len(parts)))
		}
	}
	key := path.Join(parts[:keep]...)
	if n.Language == extract.LangTypeScript {
		return "c:" + key, parts[keep-1]
	}
	return "c:" + key, key
}

// closerToTop reports whether folder dir is nearer the repository root than
// folder best, so its package describes their component better: the
// package that names a component (internal/app for "app") before those
// inside it. Ties go to the earlier name. none says best is unset.
func closerToTop(dir, best string, none bool) bool {
	if none {
		return true
	}
	if a, b := strings.Count(dir, "/"), strings.Count(best, "/"); a != b {
		return a < b
	}
	return dir < best
}

// autoDepth picks the deepest level with at most limit repository
// components, and at least level 1.
func autoDepth(g *extract.Graph, f folders, maxD, limit int) int {
	best := 1
	for depth := 1; depth <= maxD; depth++ {
		ids := map[string]bool{}
		for _, n := range g.Nodes {
			if n.Kind == extract.KindPackage {
				id, _ := componentKey(n, f, depth)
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
func collapse(g *extract.Graph, f folders, depth int) *Diagram {
	comps := map[string]*Component{}
	langs := map[string]map[extract.Language]bool{}
	of := map[string]string{} // node ID -> component ID
	// The folder of the package each component's Doc came from.
	docDir := map[string]string{}
	// Whether each program component has a main package outside cmd/.
	app := map[string]bool{}

	for _, n := range g.Nodes {
		id, name := n.ID, n.Name
		kind := KindExternal
		if n.Kind == extract.KindPackage {
			id, name = componentKey(n, f, depth)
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
				c.Main = true
				app[id] = app[id] || !underCmd(n.Dir)
			}
			if n.Doc != "" && closerToTop(n.Dir, docDir[id], c.Doc == "") {
				c.Doc, docDir[id] = n.Doc, n.Dir
			}
		}
	}

	// Programs under cmd/ are tools only beside one that is not: when every
	// program is under cmd/, they are the repository's programs.
	hasApp := false
	for _, isApp := range app {
		hasApp = hasApp || isApp
	}
	for id, isApp := range app {
		comps[id].Tool = hasApp && !isApp
	}

	type linkKey struct {
		from, to string
		kind     extract.EdgeKind
	}
	links := map[linkKey]int{}
	for _, e := range g.Edges {
		from, to := of[e.From], of[e.To]
		if from != "" && to != "" && from != to {
			links[linkKey{from, to, e.Kind}] += e.Imports
		}
	}

	for _, src := range g.Sources {
		c := comps[of[src.Node]]
		if c == nil {
			continue
		}
		s := Source{Path: src.Path, Imports: src.Imports}
		for _, call := range src.Calls {
			if to := of[call]; to != "" {
				s.Calls = append(s.Calls, to)
			}
		}
		slices.Sort(s.Calls)
		s.Calls = slices.Compact(s.Calls)
		c.Sources = append(c.Sources, s)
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
		d.Links = append(d.Links, Link{From: k.from, To: k.to, Kind: k.kind, Imports: imports})
	}
	sortLinks(d.Links)
	return d
}

// MergedID is the ID of the component that merges the components with ids.
// It does not depend on their order, or on which of them exist at a detail
// level, so a merge keeps its ID.
func MergedID(ids []string) string {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	return "m:" + strings.Join(slices.Compact(sorted), "+")
}

// MergeGroup returns the components that merging the ones with ids in d
// joins: a merged component stands for its members, so merging it with
// another adds that one to the group. Repository code cannot be merged with
// outside libraries.
func MergeGroup(d *Diagram, ids []string) ([]string, error) {
	byID := map[string]Component{}
	for _, c := range d.Components {
		byID[c.ID] = c
	}
	chosen := slices.Clone(ids)
	slices.Sort(chosen)
	if len(slices.Compact(chosen)) < 2 {
		return nil, errors.New("choose two or more boxes to merge")
	}
	var group []string
	external, internal := false, false
	for _, id := range ids {
		c, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("there is no box %q to merge", id)
		}
		if c.Kind == KindExternal {
			external = true
		} else {
			internal = true
		}
		if len(c.Members) == 0 {
			group = append(group, c.ID)
		}
		for _, m := range c.Members {
			group = append(group, m.ID)
		}
	}
	slices.Sort(group)
	group = slices.Compact(group)
	if external && internal {
		return nil, errors.New("outside libraries can only be merged with other outside libraries")
	}
	return group, nil
}

// merge joins the components of each group into one, and redirects their
// links and calls to it. Members missing from d are skipped, and so are
// groups that mix repository code with outside libraries, or with fewer
// than two members left.
func merge(d *Diagram, groups [][]string) {
	into := map[string]string{} // member ID -> merged component ID
	for _, group := range groups {
		var members []Component
		external := 0
		for _, c := range d.Components {
			if slices.Contains(group, c.ID) && into[c.ID] == "" {
				members = append(members, c)
				if c.Kind == KindExternal {
					external++
				}
			}
		}
		if len(members) < 2 || (external > 0 && external < len(members)) {
			continue
		}
		merged := joined(MergedID(group), members)
		for _, m := range members {
			into[m.ID] = merged.ID
		}
		d.Components = filter(d.Components, func(c Component) bool { return into[c.ID] != merged.ID })
		d.Components = append(d.Components, merged)
	}
	if len(into) == 0 {
		return
	}

	to := func(id string) string {
		if m := into[id]; m != "" {
			return m
		}
		return id
	}
	type linkKey struct {
		from, to string
		kind     extract.EdgeKind
	}
	links := map[linkKey]int{}
	for _, l := range d.Links {
		if from, to := to(l.From), to(l.To); from != to {
			links[linkKey{from, to, l.Kind}] += l.Imports
		}
	}
	d.Links = d.Links[:0]
	for k, imports := range links {
		d.Links = append(d.Links, Link{From: k.from, To: k.to, Kind: k.kind, Imports: imports})
	}
	sortLinks(d.Links)
	for i := range d.Components {
		for j := range d.Components[i].Sources {
			s := &d.Components[i].Sources[j]
			for k, call := range s.Calls {
				s.Calls[k] = to(call)
			}
			slices.Sort(s.Calls)
			s.Calls = slices.Compact(s.Calls)
		}
	}
}

// joined returns one component holding everything in members.
func joined(id string, members []Component) Component {
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	c := Component{ID: id, Kind: KindModule}
	var names []string
	tools := true
	for _, m := range members {
		names = append(names, m.Name)
		c.Members = append(c.Members, Member{ID: m.ID, Name: m.Name})
		c.Languages = append(c.Languages, m.Languages...)
		c.Packages = append(c.Packages, m.Packages...)
		c.Sources = append(c.Sources, m.Sources...)
		c.Files += m.Files
		if m.Main {
			c.Main = true
			tools = tools && m.Tool
		}
		if c.Doc == "" {
			c.Doc = m.Doc
		}
		if m.Kind == KindExternal {
			c.Kind = KindExternal
		}
	}
	c.Name = strings.Join(names, " + ")
	c.Tool = c.Main && tools
	if c.Main {
		c.Kind = KindEntry
	}
	slices.Sort(c.Languages)
	c.Languages = slices.Compact(c.Languages)
	slices.Sort(c.Packages)
	c.Packages = slices.Compact(c.Packages)
	sort.Slice(c.Sources, func(i, j int) bool { return c.Sources[i].Path < c.Sources[j].Path })
	return c
}

// underCmd reports whether folder dir is inside a folder named cmd, where
// Go repositories keep their commands.
func underCmd(dir string) bool {
	return slices.Contains(strings.Split(dir, "/"), "cmd")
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

// reduce removes import links between repository components that a longer
// path of imports already implies: A→C goes if A→B→C exists. Links are
// checked one at a time against what is left, so components stay connected
// even when they import each other in a cycle. Links to external libraries
// are kept: they show what each component uses directly. Calls are kept
// too: the frontend calling a package is not implied by Go code importing
// it. It returns how many it removed.
func reduce(d *Diagram) int {
	external := map[string]bool{}
	for _, c := range d.Components {
		if c.Kind == KindExternal {
			external[c.ID] = true
		}
	}
	reducible := func(l Link) bool { return l.Kind == extract.EdgeImport && !external[l.To] }
	out := map[string]map[string]bool{}
	for _, l := range d.Links {
		if reducible(l) {
			if out[l.From] == nil {
				out[l.From] = map[string]bool{}
			}
			out[l.From][l.To] = true
		}
	}

	removed := 0
	kept := d.Links[:0]
	for _, l := range d.Links {
		if reducible(l) && reachableWithout(out, l.From, l.To) {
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
// components, from their direct links. An entry uses other repository code,
// by import or call, and either is used by nothing or holds a file where
// the code starts (startFiles): a frontend's main.tsx, even when its pages
// import helpers back from the same folder. A shared library is imported by
// two or more components that are not tools: a frontend calling a feature
// that the app also wires up does not make the feature shared.
func classify(d *Diagram) {
	external := map[string]bool{}
	tool := map[string]bool{}
	for _, c := range d.Components {
		external[c.ID] = c.Kind == KindExternal
		tool[c.ID] = c.Tool
	}
	used := map[string]bool{}
	importers := map[string]int{}
	usesInternal := map[string]bool{}
	for _, l := range d.Links {
		if external[l.To] {
			continue
		}
		used[l.To] = true
		usesInternal[l.From] = true
		if l.Kind == extract.EdgeImport && !tool[l.From] {
			importers[l.To]++
		}
	}
	starts := startFiles(d.Components)
	for i := range d.Components {
		c := &d.Components[i]
		switch {
		case c.Kind != KindModule:
		case usesInternal[c.ID] && (!used[c.ID] || starts[c.ID]):
			c.Kind = KindEntry
		case importers[c.ID] >= 2:
			c.Kind = KindLibrary
		}
	}
}

// testFilePattern matches TypeScript and JavaScript test and story files,
// which nothing imports but which are not where the code starts.
const testFilePattern = `(^|/)__tests__/|\.(test|spec|stories)\.[^./]+$`

// startFiles returns the components holding a file that nothing imports
// and that imports other repository files: where the code starts, such as
// a frontend's main.tsx.
func startFiles(components []Component) map[string]bool {
	imported := map[string]bool{}
	for _, c := range components {
		for _, s := range c.Sources {
			for _, imp := range s.Imports {
				imported[imp] = true
			}
		}
	}
	tests := regexp.MustCompile(testFilePattern)
	starts := map[string]bool{}
	for _, c := range components {
		for _, s := range c.Sources {
			if !imported[s.Path] && len(s.Imports) > 0 && !tests.MatchString(s.Path) {
				starts[c.ID] = true
			}
		}
	}
	return starts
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
		a, b := ls[i], ls[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.To != b.To {
			return a.To < b.To
		}
		return a.Kind < b.Kind
	})
}

func filter[T any](xs []T, keep func(T) bool) []T {
	return slices.DeleteFunc(xs, func(x T) bool { return !keep(x) })
}
