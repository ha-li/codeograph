package extract

import (
	"path"
	"slices"
	"sort"
	"strings"
)

// Kind says what a node stands for.
type Kind string

const (
	// KindPackage is a package or folder inside the repository.
	KindPackage Kind = "package"
	// KindExternal is a library from outside the repository.
	KindExternal Kind = "external"
)

// Language is the language a node's code is written in.
type Language string

const (
	LangGo         Language = "go"
	LangTypeScript Language = "typescript" // TypeScript and JavaScript
)

// Node is a package in the repository or an external library.
type Node struct {
	// ID is unique in the graph, e.g. "go:example.com/m/internal/a" or
	// "npm:react".
	ID string
	// Name is for display: a folder path for repository packages, a module
	// or package name for external libraries.
	Name string
	// Dir is the node's folder relative to the repository root, "." for the
	// root; empty for external libraries.
	Dir      string
	Kind     Kind
	Language Language
	// Files is how many of the repository's files belong to the node; zero
	// for external libraries.
	Files int
	// Main is set for Go packages named main: programs, not libraries.
	Main bool
	// Doc is the first sentence of the package's documentation, as go doc
	// shows it, or "" if it has none.
	Doc string
}

// EdgeKind says how one node uses another.
type EdgeKind string

const (
	// EdgeImport is code importing other code.
	EdgeImport EdgeKind = "import"
	// EdgeCall is frontend code calling a Go package while the app runs,
	// through the bindings Wails generates for that package.
	EdgeCall EdgeKind = "call"
)

// bindingsDir is the folder Wails generates frontend bindings in. Inside
// it, each Go package the frontend can call has a folder named after the
// package's import path, such as
// frontend/bindings/example.com/m/internal/store.
const bindingsDir = "bindings"

// Edge says that one node uses another.
type Edge struct {
	From, To string
	Kind     EdgeKind
	// Imports is how many import statements make up the edge. For a call,
	// they are imports of the Go package's bindings.
	Imports int
}

// SourceFile is a TypeScript or JavaScript file and the repository code it
// uses, for looking inside the folder node it belongs to.
type SourceFile struct {
	// Path is the file's path relative to the repository root.
	Path string
	// Node is the ID of the node for the file's folder.
	Node string
	// Imports are the paths of the repository files it imports, sorted.
	Imports []string
	// Calls are the IDs of the Go packages it calls through Wails
	// bindings, sorted.
	Calls []string
}

// Graph is the raw dependency graph of a repository.
type Graph struct {
	// Nodes are sorted by ID.
	Nodes []Node
	// Sources are the repository's TypeScript and JavaScript files, sorted
	// by path. Generated Wails bindings are left out.
	Sources []SourceFile
	// Edges are sorted by From, then To, then Kind.
	Edges []Edge
	// Files counts the source files read, by language.
	Files map[Language]int
	// Skipped counts source files that could not be read or parsed.
	Skipped int
}

// edgeKey identifies an edge while the graph is built.
type edgeKey struct {
	from, to string
	kind     EdgeKind
}

// builder collects nodes and edges while files are read.
type builder struct {
	nodes   map[string]*Node
	edges   map[edgeKey]int
	sources map[string]*SourceFile // by path
	files   map[Language]int
	skipped int
}

func newBuilder() *builder {
	return &builder{
		nodes:   map[string]*Node{},
		edges:   map[edgeKey]int{},
		sources: map[string]*SourceFile{},
		files:   map[Language]int{},
	}
}

// node returns the node with id, adding it if it is new.
func (b *builder) node(id, name, dir string, kind Kind, lang Language) *Node {
	if n, ok := b.nodes[id]; ok {
		return n
	}
	n := &Node{ID: id, Name: name, Dir: dir, Kind: kind, Language: lang}
	b.nodes[id] = n
	return n
}

// edge records one import from one node to another. Imports within a node
// are not edges.
func (b *builder) edge(from, to string) {
	if from != to {
		b.edges[edgeKey{from, to, EdgeImport}]++
	}
}

// linkBindings replaces the frontend's imports of Wails bindings with call
// edges to the Go packages the bindings stand for, and removes the bindings
// themselves: they are generated glue, not code anyone wrote, and the call
// is what they mean. A bindings folder is one inside a folder named
// bindingsDir whose path ends with the import path of a Go package in the
// repository.
func (b *builder) linkBindings() {
	goPackages := map[string]string{} // import path -> node ID
	for id := range b.nodes {
		// Packages outside any module ("go:./dir") have no import path.
		if imp, ok := strings.CutPrefix(id, "go:"); ok && !strings.HasPrefix(imp, "./") {
			goPackages[imp] = id
		}
	}

	calls := map[string]string{} // bindings node ID -> Go package node ID
	roots := map[string]bool{}
	for id, n := range b.nodes {
		if n.Language != LangTypeScript || n.Kind != KindPackage {
			continue
		}
		for imp, goID := range goPackages {
			if root, ok := strings.CutSuffix(n.Dir, "/"+imp); ok && path.Base(root) == bindingsDir {
				calls[id] = goID
				roots[root] = true
			}
		}
	}
	if len(roots) == 0 {
		return
	}

	// Everything under a bindings folder is generated, including the
	// bindings of outside packages, which no repository package matches.
	generated := map[string]bool{}
	for id, n := range b.nodes {
		if n.Language != LangTypeScript {
			continue
		}
		for root := range roots {
			if n.Dir == root || strings.HasPrefix(n.Dir, root+"/") {
				generated[id] = true
			}
		}
	}

	edges := map[edgeKey]int{}
	for k, count := range b.edges {
		switch {
		case generated[k.from]:
		case generated[k.to]:
			if goID, ok := calls[k.to]; ok {
				edges[edgeKey{k.from, goID, EdgeCall}] += count
			}
		default:
			edges[k] += count
		}
	}
	b.edges = edges
	for id := range generated {
		delete(b.nodes, id)
	}

	// The same for each file: imports of bindings become calls.
	for p, s := range b.sources {
		if generated[s.Node] {
			delete(b.sources, p)
			continue
		}
		var kept []string
		for _, imp := range s.Imports {
			folder := tsID(path.Dir(imp))
			if !generated[folder] {
				kept = append(kept, imp)
			} else if goID, ok := calls[folder]; ok {
				s.Calls = append(s.Calls, goID)
			}
		}
		s.Imports = kept
	}

	// A library only the bindings used, such as the Wails runtime, is no
	// longer used by anything in the graph.
	used := map[string]bool{}
	for k := range b.edges {
		used[k.to] = true
	}
	for id, n := range b.nodes {
		if n.Kind == KindExternal && !used[id] {
			delete(b.nodes, id)
		}
	}
}

// graph returns what was collected, in a stable order.
func (b *builder) graph() *Graph {
	g := &Graph{Files: b.files, Skipped: b.skipped}
	for _, n := range b.nodes {
		g.Nodes = append(g.Nodes, *n)
	}
	sort.Slice(g.Nodes, func(i, j int) bool { return g.Nodes[i].ID < g.Nodes[j].ID })
	for k, count := range b.edges {
		g.Edges = append(g.Edges, Edge{From: k.from, To: k.to, Kind: k.kind, Imports: count})
	}
	for _, s := range b.sources {
		f := *s
		slices.Sort(f.Imports)
		f.Imports = slices.Compact(f.Imports)
		slices.Sort(f.Calls)
		f.Calls = slices.Compact(f.Calls)
		g.Sources = append(g.Sources, f)
	}
	sort.Slice(g.Sources, func(i, j int) bool { return g.Sources[i].Path < g.Sources[j].Path })
	sort.Slice(g.Edges, func(i, j int) bool {
		a, c := g.Edges[i], g.Edges[j]
		if a.From != c.From {
			return a.From < c.From
		}
		if a.To != c.To {
			return a.To < c.To
		}
		return a.Kind < c.Kind
	})
	return g
}
