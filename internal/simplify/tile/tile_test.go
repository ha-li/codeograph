package tile

import (
	"strings"
	"testing"

	"github.com/ha-li/codeograph/internal/extract"
)

func TestSimplifyWithoutGraph(t *testing.T) {
	tile, _ := New()
	if _, err := tile.Simplify(0); err == nil || !strings.Contains(err.Error(), "extract the repository first") {
		t.Errorf("err = %v, want extract-first", err)
	}
}

func TestSimplifyUsesGraphFromSetter(t *testing.T) {
	a := extract.Node{ID: "go:m/a", Name: "a", Dir: "a", Kind: extract.KindPackage, Language: extract.LangGo, Files: 2, Main: true}
	b := extract.Node{ID: "go:m/b", Name: "b", Dir: "b", Kind: extract.KindPackage, Language: extract.LangGo, Files: 1}
	x := extract.Node{ID: "gomod:x", Name: "x", Kind: extract.KindExternal, Language: extract.LangGo}
	g := &extract.Graph{
		Nodes: []extract.Node{a, b, x},
		Edges: []extract.Edge{{From: a.ID, To: b.ID, Imports: 2}, {From: b.ID, To: x.ID, Imports: 1}},
	}

	tile, setGraph := New()
	setGraph(g)
	d, err := tile.Simplify(-3) // negative means automatic
	if err != nil {
		t.Fatal(err)
	}
	if d.Depth != 1 || len(d.Components) != 3 || len(d.Links) != 2 {
		t.Fatalf("diagram = %+v", d)
	}
	if c := d.Components[0]; c.ID != "c:a" || c.Kind != "entry" || c.Files != 2 {
		t.Errorf("first component = %+v, want entry a", c)
	}
	if c := d.Components[2]; c.Kind != "external" || c.Packages == nil || c.Languages[0] != "go" {
		t.Errorf("external = %+v, want non-nil packages", c)
	}
	if l := d.Links[0]; l != (Link{From: "c:a", To: "c:b", Imports: 2}) {
		t.Errorf("link = %+v", l)
	}

	setGraph(nil)
	if _, err := tile.Simplify(0); err == nil {
		t.Error("want an error once the graph is cleared")
	}
}
