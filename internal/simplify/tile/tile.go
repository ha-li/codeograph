// Package tile is the simplify stage's Wails service: the method the
// frontend calls to turn the extracted graph into a diagram at a chosen
// detail level.
//
// It has no Wails dependency.
package tile

import (
	"errors"
	"sync"

	"github.com/ha-li/codeograph/internal/extract"
	"github.com/ha-li/codeograph/internal/simplify"
)

// Component is a box in the diagram.
type Component struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Languages []string `json:"languages"`
	Packages  []string `json:"packages"`
	Files     int      `json:"files"`
}

// Link says that one component uses another.
type Link struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Imports int    `json:"imports"`
}

// Diagram is the simplified graph, for display.
type Diagram struct {
	Depth           int         `json:"depth"`
	MaxDepth        int         `json:"maxDepth"`
	Components      []Component `json:"components"`
	Links           []Link      `json:"links"`
	RedundantLinks  int         `json:"redundantLinks"`
	HiddenExternals int         `json:"hiddenExternals"`
}

// SimplifyTile simplifies the graph the extract stage hands it.
type SimplifyTile struct {
	mu    sync.Mutex
	graph *extract.Graph
}

// New returns a SimplifyTile and the function that gives it the current
// graph. The function is separate, not a method, because Wails exposes every
// exported method to the frontend, and only the extract stage should set the
// graph.
func New() (*SimplifyTile, func(*extract.Graph)) {
	t := &SimplifyTile{}
	return t, t.setGraph
}

func (t *SimplifyTile) setGraph(g *extract.Graph) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.graph = g
}

// Simplify builds the diagram at the given detail level; 0 picks one
// automatically.
func (t *SimplifyTile) Simplify(depth int) (*Diagram, error) {
	t.mu.Lock()
	g := t.graph
	t.mu.Unlock()
	if g == nil {
		return nil, errors.New("extract the repository first")
	}
	// The graph is shared and never changed after extraction; Simplify
	// only reads it.
	return view(simplify.Simplify(g, simplify.Options{Depth: max(depth, 0)})), nil
}

// view converts a diagram for the frontend.
func view(d *simplify.Diagram) *Diagram {
	out := &Diagram{
		Depth:           d.Depth,
		MaxDepth:        d.MaxDepth,
		RedundantLinks:  d.RedundantLinks,
		HiddenExternals: d.HiddenExternals,
		Components:      []Component{},
		Links:           []Link{},
	}
	for _, c := range d.Components {
		out.Components = append(out.Components, Component{
			ID:        c.ID,
			Name:      c.Name,
			Kind:      string(c.Kind),
			Languages: nonNil(c.Languages),
			Packages:  nonNil(c.Packages),
			Files:     c.Files,
		})
	}
	for _, l := range d.Links {
		out.Links = append(out.Links, Link(l))
	}
	return out
}

// nonNil returns an empty slice for nil, so the frontend gets [] not null.
func nonNil(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}
