package simplify

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/ha-li/codeograph/internal/extract"
)

// pkg is a repository package in folder dir.
func pkg(dir string, files int) extract.Node {
	name := dir
	if dir == "." {
		name = "repo"
	}
	return extract.Node{ID: "go:m/" + dir, Name: name, Dir: dir, Kind: extract.KindPackage, Language: extract.LangGo, Files: files}
}

func ext(name string) extract.Node {
	return extract.Node{ID: "gomod:" + name, Name: name, Kind: extract.KindExternal, Language: extract.LangGo}
}

func edge(from, to extract.Node) extract.Edge {
	return extract.Edge{From: from.ID, To: to.ID, Imports: 1}
}

func links(d *Diagram) []string {
	var out []string
	for _, l := range d.Links {
		out = append(out, l.From+" -> "+l.To+" ("+strconv.Itoa(l.Imports)+")")
	}
	return out
}

func component(d *Diagram, id string) *Component {
	for i := range d.Components {
		if d.Components[i].ID == id {
			return &d.Components[i]
		}
	}
	return nil
}

func TestCollapseByFolder(t *testing.T) {
	root := pkg(".", 1)
	root.Main = true
	imp := pkg("internal/importer", 3)
	git := pkg("internal/importer/git", 2)
	app := pkg("internal/app", 2)
	web := extract.Node{ID: "ts:frontend/src", Name: "frontend/src", Dir: "frontend/src", Kind: extract.KindPackage, Language: extract.LangTypeScript, Files: 4}
	g := &extract.Graph{
		Nodes: []extract.Node{root, imp, git, app, web},
		Edges: []extract.Edge{edge(root, app), edge(app, imp), edge(app, git), edge(imp, git)},
	}

	d := Simplify(g, Options{Depth: 1})
	if d.Depth != 1 || d.MaxDepth != 2 {
		t.Errorf("depth = %d max = %d, want 1 and 2", d.Depth, d.MaxDepth)
	}
	if c := component(d, "c:importer"); c == nil || c.Files != 5 ||
		!reflect.DeepEqual(c.Packages, []string{"internal/importer", "internal/importer/git"}) {
		t.Errorf("importer = %+v, want both importer packages", c)
	}
	if c := component(d, "c:."); c == nil || c.Name != "repo" || c.Kind != KindEntry {
		t.Errorf("root = %+v, want entry named repo", c)
	}
	// "src" is a wrapper but not the last folder, so frontend/src is
	// "frontend".
	if c := component(d, "c:frontend"); c == nil || !reflect.DeepEqual(c.Languages, []extract.Language{extract.LangTypeScript}) {
		t.Errorf("frontend = %+v", c)
	}
	// app's two imports of importer packages merge; the import inside
	// importer disappears.
	want := []string{"c:. -> c:app (1)", "c:app -> c:importer (2)"}
	if got := links(d); !reflect.DeepEqual(got, want) {
		t.Errorf("links = %q, want %q", got, want)
	}

	d = Simplify(g, Options{Depth: 2})
	if component(d, "c:importer/git") == nil {
		t.Error("depth 2 should split importer/git out")
	}
	// app -> importer/git is implied by app -> importer -> importer/git.
	if d.RedundantLinks != 1 {
		t.Errorf("redundant = %d, want 1; links %q", d.RedundantLinks, links(d))
	}
}

func TestWrapperOnlyFolder(t *testing.T) {
	// A folder made only of wrappers keeps its last name.
	g := &extract.Graph{Nodes: []extract.Node{pkg("internal", 1), pkg("cmd", 1), pkg("src/lib", 1)}}
	d := Simplify(g, Options{})
	for _, id := range []string{"c:internal", "c:cmd", "c:lib"} {
		if component(d, id) == nil {
			t.Errorf("missing %s in %+v", id, d.Components)
		}
	}
}

func TestAutoDepth(t *testing.T) {
	var nodes []extract.Node
	for i := 0; i < 3; i++ {
		for j := 0; j < 5; j++ {
			nodes = append(nodes, pkg("a"+strconv.Itoa(i)+"/b"+strconv.Itoa(j), 1))
		}
	}
	g := &extract.Graph{Nodes: nodes}
	if d := Simplify(g, Options{}); d.Depth != 1 {
		t.Errorf("15 packages over the default limit of 12: depth = %d, want 1", d.Depth)
	}
	if d := Simplify(g, Options{MaxComponents: 20}); d.Depth != 2 {
		t.Errorf("depth = %d, want 2", d.Depth)
	}
	if d := Simplify(g, Options{MaxComponents: 10}); d.Depth != 1 || len(d.Components) != 3 {
		t.Errorf("depth = %d with %d components, want 1 and 3", d.Depth, len(d.Components))
	}
	if d := Simplify(g, Options{Depth: 9}); d.Depth != 2 {
		t.Errorf("depth beyond the folders = %d, want 2", d.Depth)
	}
}

func TestClassify(t *testing.T) {
	ui, api, store, util, tool := pkg("ui", 1), pkg("api", 1), pkg("store", 1), pkg("util", 1), pkg("tool", 1)
	g := &extract.Graph{
		Nodes: []extract.Node{ui, api, store, util, tool},
		Edges: []extract.Edge{edge(ui, api), edge(api, store), edge(ui, util), edge(api, util), edge(store, util)},
	}
	d := Simplify(g, Options{})
	want := map[string]Kind{"c:ui": KindEntry, "c:api": KindModule, "c:store": KindModule, "c:util": KindLibrary, "c:tool": KindModule}
	for id, kind := range want {
		if c := component(d, id); c == nil || c.Kind != kind {
			t.Errorf("%s = %+v, want %s", id, c, kind)
		}
	}
	// util is a library by its three direct users, even though ui -> util
	// and api -> util are redundant.
	if d.RedundantLinks != 2 {
		t.Errorf("redundant = %d, want 2; links %q", d.RedundantLinks, links(d))
	}
	var order []string
	for _, c := range d.Components {
		order = append(order, c.Name)
	}
	if want := []string{"ui", "api", "store", "tool", "util"}; !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
}

func TestCycleStaysConnected(t *testing.T) {
	a, b, c := pkg("a", 1), pkg("b", 1), pkg("c", 1)
	g := &extract.Graph{
		Nodes: []extract.Node{a, b, c},
		Edges: []extract.Edge{edge(a, b), edge(b, a), edge(a, c), edge(b, c)},
	}
	d := Simplify(g, Options{})
	// a -> c and b -> c each look implied by the other; only one may go.
	if d.RedundantLinks != 1 || len(d.Links) != 3 {
		t.Errorf("links = %q, redundant = %d", links(d), d.RedundantLinks)
	}
}

func TestTopExternals(t *testing.T) {
	a, b := pkg("a", 1), pkg("b", 1)
	x, y, z := ext("x"), ext("y"), ext("z")
	g := &extract.Graph{
		Nodes: []extract.Node{a, b, x, y, z},
		Edges: []extract.Edge{edge(a, x), edge(b, x), edge(a, y), edge(a, z), edge(a, b)},
	}
	d := Simplify(g, Options{MaxExternals: 2})
	if d.HiddenExternals != 1 || component(d, "gomod:x") == nil || component(d, "gomod:y") == nil || component(d, "gomod:z") != nil {
		t.Errorf("hidden = %d, components %+v; want x and y kept", d.HiddenExternals, d.Components)
	}
	// Links to libraries are never redundant: a -> x stays though a -> b -> x.
	if d.RedundantLinks != 0 {
		t.Errorf("redundant = %d, want 0", d.RedundantLinks)
	}
	if d := Simplify(g, Options{MaxExternals: -1}); d.HiddenExternals != 3 || len(d.Links) != 1 {
		t.Errorf("no externals: hidden = %d links %q", d.HiddenExternals, links(d))
	}
}

func TestEmptyGraph(t *testing.T) {
	d := Simplify(&extract.Graph{}, Options{})
	if d.Depth != 1 || len(d.Components) != 0 {
		t.Errorf("empty = %+v", d)
	}
}
