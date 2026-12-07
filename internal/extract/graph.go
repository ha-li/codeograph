package extract

import (
	"sort"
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
}

// Edge says that one node imports another.
type Edge struct {
	From, To string
	// Imports is how many import statements make up the edge.
	Imports int
}

// Graph is the raw dependency graph of a repository.
type Graph struct {
	// Nodes are sorted by ID.
	Nodes []Node
	// Edges are sorted by From, then To.
	Edges []Edge
	// Files counts the source files read, by language.
	Files map[Language]int
	// Skipped counts source files that could not be read or parsed.
	Skipped int
}

// builder collects nodes and edges while files are read.
type builder struct {
	nodes   map[string]*Node
	edges   map[[2]string]int
	files   map[Language]int
	skipped int
}

func newBuilder() *builder {
	return &builder{
		nodes: map[string]*Node{},
		edges: map[[2]string]int{},
		files: map[Language]int{},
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
		b.edges[[2]string{from, to}]++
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
		g.Edges = append(g.Edges, Edge{From: k[0], To: k[1], Imports: count})
	}
	sort.Slice(g.Edges, func(i, j int) bool {
		if g.Edges[i].From != g.Edges[j].From {
			return g.Edges[i].From < g.Edges[j].From
		}
		return g.Edges[i].To < g.Edges[j].To
	})
	return g
}
