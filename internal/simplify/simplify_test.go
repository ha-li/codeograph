package simplify

import (
	"reflect"
	"slices"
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
	return extract.Edge{From: from.ID, To: to.ID, Kind: extract.EdgeImport, Imports: 1}
}

func call(from, to extract.Node) extract.Edge {
	return extract.Edge{From: from.ID, To: to.ID, Kind: extract.EdgeCall, Imports: 1}
}

func links(d *Diagram) []string {
	var out []string
	for _, l := range d.Links {
		arrow := " -> "
		if l.Kind == extract.EdgeCall {
			arrow = " -calls-> "
		}
		out = append(out, l.From+arrow+l.To+" ("+strconv.Itoa(l.Imports)+")")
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

func TestComponentDocAndMain(t *testing.T) {
	app := pkg("internal/app", 1)
	app.Doc = "Package app assembles the application."
	tray := pkg("internal/app/tray", 1)
	tray.Doc = "Package tray adds a menu bar icon."
	version := pkg("internal/app/version", 1) // no doc
	tool := pkg("cmd/tool", 1)
	tool.Main = true
	tool.Doc = "Command tool checks versions."
	root := pkg(".", 1)
	root.Main = true // no doc
	lib := pkg("internal/lib", 1)
	g := &extract.Graph{
		Nodes: []extract.Node{tray, version, app, tool, root, lib},
		Edges: []extract.Edge{edge(root, app), edge(tool, version), edge(app, lib), edge(tool, lib)},
	}

	d := Simplify(g, Options{Depth: 1})
	// The package that names the component describes it, not one inside.
	if c := component(d, "c:app"); c == nil || c.Doc != app.Doc || c.Main {
		t.Errorf("app = %+v, want its own doc and not main", c)
	}
	// cmd/tool is a tool: the repository has a program outside cmd/.
	if c := component(d, "c:tool"); c == nil || !c.Main || !c.Tool || c.Kind != KindEntry || c.Doc != tool.Doc {
		t.Errorf("tool = %+v, want a documented main entry that is a tool", c)
	}
	if c := component(d, "c:."); c == nil || !c.Main || c.Tool || c.Doc != "" {
		t.Errorf("root = %+v, want main without doc, not a tool", c)
	}
	// app and the tool import lib, but a tool's imports do not make a
	// component shared.
	if c := component(d, "c:lib"); c == nil || c.Main || c.Kind != KindModule {
		t.Errorf("lib = %+v, want a module", c)
	}

	// At depth 2 the subpackage is its own component with its own doc.
	d = Simplify(g, Options{Depth: 2})
	if c := component(d, "c:app/tray"); c == nil || c.Doc != tray.Doc {
		t.Errorf("app/tray = %+v, want the tray doc", c)
	}
}

func TestToolsOnlyBesideAnApp(t *testing.T) {
	// Every program is under cmd/: they are the programs, not tools.
	a, b := pkg("cmd/a", 1), pkg("cmd/b", 1)
	a.Main, b.Main = true, true
	lib := pkg("internal/lib", 1)
	d := Simplify(&extract.Graph{Nodes: []extract.Node{a, b, lib}, Edges: []extract.Edge{edge(a, lib), edge(b, lib)}}, Options{Depth: 1})
	for _, id := range []string{"c:a", "c:b"} {
		if c := component(d, id); c == nil || !c.Main || c.Tool {
			t.Errorf("%s = %+v, want a program, not a tool", id, c)
		}
	}
	if c := component(d, "c:lib"); c == nil || c.Kind != KindLibrary {
		t.Errorf("lib = %+v, want a library: two programs import it", c)
	}
}

func TestCalls(t *testing.T) {
	// A Wails app: main wires up the features, and the frontend calls them.
	root := pkg(".", 1)
	root.Main = true
	app, notes, store := pkg("internal/app", 1), pkg("internal/notes", 1), pkg("internal/store", 1)
	ui := extract.Node{ID: "ts:frontend/src", Name: "frontend/src", Dir: "frontend/src", Kind: extract.KindPackage, Language: extract.LangTypeScript, Files: 3}
	g := &extract.Graph{
		Nodes: []extract.Node{root, app, notes, store, ui},
		Edges: []extract.Edge{
			edge(root, app), edge(app, notes), edge(app, store), edge(notes, store),
			call(ui, notes), call(ui, app),
		},
	}
	d := Simplify(g, Options{Depth: 1})
	// app -> store is implied by app -> notes -> store; the calls are
	// kept even though app -> notes connects the same boxes.
	want := []string{
		"c:. -> c:app (1)",
		"c:app -> c:notes (1)",
		"c:frontend -calls-> c:app (1)",
		"c:frontend -calls-> c:notes (1)",
		"c:notes -> c:store (1)",
	}
	if got := links(d); !reflect.DeepEqual(got, want) {
		t.Errorf("links:\n got  %q\n want %q", got, want)
	}
	if d.RedundantLinks != 1 {
		t.Errorf("redundant = %d, want 1", d.RedundantLinks)
	}
	// The frontend is used by nothing and calls the backend: an entry, but
	// not a program.
	if c := component(d, "c:frontend"); c == nil || c.Kind != KindEntry || c.Main {
		t.Errorf("frontend = %+v, want an entry that is not main", c)
	}
	// notes is imported by app and called by the frontend: one importer,
	// so a module, not a shared library.
	if c := component(d, "c:notes"); c == nil || c.Kind != KindModule {
		t.Errorf("notes = %+v, want a module", c)
	}
	// store is imported by app and notes, before the redundant link goes.
	if c := component(d, "c:store"); c == nil || c.Kind != KindLibrary {
		t.Errorf("store = %+v, want a library", c)
	}
}

func TestPagesAreComponents(t *testing.T) {
	ts := func(dir string) extract.Node {
		return extract.Node{ID: "ts:" + dir, Name: dir, Dir: dir, Kind: extract.KindPackage, Language: extract.LangTypeScript, Files: 1}
	}
	shell, pages := ts("frontend/src"), ts("frontend/src/pages")
	notes, portfolio, financials := ts("frontend/src/pages/notes"), ts("frontend/src/pages/portfolio"), ts("frontend/src/pages/portfolio/financials")
	store := pkg("internal/store", 1)
	goPages := pkg("internal/pages/admin", 1) // Go code: the rule is for frontends
	g := &extract.Graph{
		Nodes: []extract.Node{shell, pages, notes, portfolio, financials, store, goPages},
		Edges: []extract.Edge{edge(shell, notes), edge(shell, portfolio), edge(portfolio, financials), call(financials, store)},
		Sources: []extract.SourceFile{
			{Path: "frontend/src/App.tsx", Node: shell.ID, Imports: []string{"frontend/src/pages/portfolio/Portfolio.tsx"}},
			{Path: "frontend/src/pages/portfolio/Portfolio.tsx", Node: portfolio.ID, Imports: []string{"frontend/src/pages/portfolio/financials/Sheet.tsx"}},
			{Path: "frontend/src/pages/portfolio/financials/Sheet.tsx", Node: financials.ID, Calls: []string{store.ID, store.ID}},
		},
	}
	d := Simplify(g, Options{Depth: 1})
	var ids []string
	for _, c := range d.Components {
		ids = append(ids, c.ID)
	}
	slices.Sort(ids)
	want := []string{"c:frontend", "c:frontend/pages", "c:frontend/pages/notes", "c:frontend/pages/portfolio", "c:pages", "c:store"}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("components = %q, want %q", ids, want)
	}
	// A page holds the files of its subfolders, and their calls name the
	// component called.
	c := component(d, "c:frontend/pages/portfolio")
	wantSources := []Source{
		{Path: "frontend/src/pages/portfolio/Portfolio.tsx", Imports: []string{"frontend/src/pages/portfolio/financials/Sheet.tsx"}},
		{Path: "frontend/src/pages/portfolio/financials/Sheet.tsx", Calls: []string{"c:store"}},
	}
	if c == nil || !reflect.DeepEqual(c.Sources, wantSources) || c.Name != "portfolio" {
		t.Errorf("portfolio = %+v, want named portfolio, with sources %+v", c, wantSources)
	}
	if c := component(d, "c:frontend/pages"); c == nil || c.Name != "pages" {
		t.Errorf("frontend/pages = %+v, want named by its last folder", c)
	}
	if c := component(d, "c:pages"); c == nil || c.Name != "pages" {
		t.Errorf("Go internal/pages/admin = %+v, want named pages", c)
	}
	if c := component(d, "c:store"); c == nil || len(c.Sources) != 0 {
		t.Errorf("store = %+v, want no sources: it is Go", c)
	}
	// At a deeper level, a page's subfolders split off as usual.
	d = Simplify(g, Options{Depth: 4})
	if component(d, "c:frontend/pages/portfolio/financials") == nil {
		t.Errorf("depth 4: financials not split off: %v", d.Components)
	}
}

func TestFrontendStartFile(t *testing.T) {
	// The shell starts the app and imports the pages; the pages import a
	// helper back from the shell. The shell is still the entry.
	ts := func(dir string) extract.Node {
		return extract.Node{ID: "ts:" + dir, Name: dir, Dir: dir, Kind: extract.KindPackage, Language: extract.LangTypeScript, Files: 2}
	}
	shell, home, notes := ts("web/src"), ts("web/src/pages/home"), ts("web/src/pages/notes")
	g := &extract.Graph{
		Nodes: []extract.Node{shell, home, notes},
		Edges: []extract.Edge{edge(shell, home), edge(shell, notes), edge(home, shell), edge(notes, shell)},
		Sources: []extract.SourceFile{
			{Path: "web/src/main.tsx", Node: shell.ID, Imports: []string{"web/src/App.tsx"}},
			{Path: "web/src/App.tsx", Node: shell.ID, Imports: []string{"web/src/pages/home/Home.tsx", "web/src/pages/notes/Notes.tsx"}},
			{Path: "web/src/format.ts", Node: shell.ID},
			{Path: "web/src/pages/home/Home.tsx", Node: home.ID, Imports: []string{"web/src/format.ts"}},
			// Nothing imports a test either, but it is not a start.
			{Path: "web/src/pages/home/Home.test.tsx", Node: home.ID, Imports: []string{"web/src/pages/home/Home.tsx"}},
			{Path: "web/src/pages/notes/Notes.tsx", Node: notes.ID, Imports: []string{"web/src/format.ts"}},
		},
	}
	d := Simplify(g, Options{Depth: 1})
	if c := component(d, "c:web"); c == nil || c.Kind != KindEntry {
		t.Errorf("shell = %+v, want the entry", c)
	}
	for _, id := range []string{"c:web/pages/home", "c:web/pages/notes"} {
		if c := component(d, id); c == nil || c.Kind != KindModule {
			t.Errorf("%s = %+v, want a module", id, c)
		}
	}
}

func TestMerge(t *testing.T) {
	root := pkg(".", 1)
	root.Main = true
	a, b, c, lib := pkg("internal/a", 2), pkg("internal/b", 3), pkg("internal/c", 1), pkg("internal/lib", 1)
	a.Doc = "Package a does a."
	ui := extract.Node{ID: "ts:web", Name: "web", Dir: "web", Kind: extract.KindPackage, Language: extract.LangTypeScript, Files: 1}
	g := &extract.Graph{
		Nodes: []extract.Node{root, a, b, c, lib, ui},
		Edges: []extract.Edge{
			edge(root, a), edge(root, b), edge(a, b), edge(a, lib), edge(b, lib), edge(c, lib),
			call(ui, a), call(ui, b),
		},
		Sources: []extract.SourceFile{{Path: "web/App.tsx", Node: ui.ID, Calls: []string{a.ID, b.ID}}},
	}
	ab := MergedID([]string{"c:b", "c:a"})
	if ab != MergedID([]string{"c:a", "c:b"}) || ab != "m:c:a+c:b" {
		t.Fatalf("MergedID = %q, want the same for any order", ab)
	}

	d := Simplify(g, Options{Depth: 1, Merges: [][]string{{"c:a", "c:b"}}})
	m := component(d, ab)
	if m == nil || m.Name != "a + b" || m.Files != 5 || m.Doc != a.Doc || len(m.Members) != 2 || m.Kind != KindModule {
		t.Fatalf("merged = %+v, want a + b with 5 files, a's doc and two members", m)
	}
	if component(d, "c:a") != nil || component(d, "c:b") != nil {
		t.Error("the members are still in the diagram")
	}
	// a -> b is inside the merged box; the two links to lib and the two
	// calls become one each, with their imports added up.
	want := []string{
		"c:. -> " + ab + " (2)",
		"c:c -> c:lib (1)",
		"c:web -calls-> " + ab + " (2)",
		ab + " -> c:lib (2)",
	}
	slices.Sort(want)
	got := links(d)
	slices.Sort(got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("links:\n got  %q\n want %q", got, want)
	}
	// lib is still imported by two components: the merged one and c.
	if l := component(d, "c:lib"); l == nil || l.Kind != KindLibrary {
		t.Errorf("lib = %+v, want a library", l)
	}
	if w := component(d, "c:web"); w == nil || !reflect.DeepEqual(w.Sources[0].Calls, []string{ab}) {
		t.Errorf("web = %+v, want its file's calls to name the merged box", w)
	}

	// A member missing at this level is skipped; one member alone, or
	// repository code with an outside library, merges nothing.
	d = Simplify(g, Options{Depth: 1, Merges: [][]string{{"c:a", "c:b", "c:gone"}, {"c:c", "c:gone"}}})
	if component(d, MergedID([]string{"c:a", "c:b", "c:gone"})) == nil || component(d, "c:c") == nil {
		t.Errorf("partial groups: %v", d.Components)
	}
}

func TestMergeGroup(t *testing.T) {
	d := &Diagram{Components: []Component{
		{ID: "c:a", Kind: KindModule},
		{ID: "c:b", Kind: KindModule},
		{ID: "m:c:c+c:d", Kind: KindModule, Members: []Member{{ID: "c:c"}, {ID: "c:d"}}},
		{ID: "npm:react", Kind: KindExternal},
	}}
	if g, err := MergeGroup(d, []string{"c:b", "m:c:c+c:d"}); err != nil || !reflect.DeepEqual(g, []string{"c:b", "c:c", "c:d"}) {
		t.Errorf("MergeGroup = %q, %v; want b with the merged box's members", g, err)
	}
	for _, ids := range [][]string{{"c:a"}, {"c:a", "c:a"}, {"m:c:c+c:d"}, {"c:a", "npm:react"}, {"c:a", "c:nope"}} {
		if _, err := MergeGroup(d, ids); err == nil {
			t.Errorf("MergeGroup(%q) = nil error, want refused", ids)
		}
	}
}

func TestEntryWithoutMain(t *testing.T) {
	// A TypeScript folder nothing imports, which imports another: an entry
	// by its links, but not a Go program.
	page := extract.Node{ID: "ts:src", Name: "src", Dir: "src", Kind: extract.KindPackage, Language: extract.LangTypeScript, Files: 1}
	comp := extract.Node{ID: "ts:components", Name: "components", Dir: "components", Kind: extract.KindPackage, Language: extract.LangTypeScript, Files: 1}
	d := Simplify(&extract.Graph{Nodes: []extract.Node{page, comp}, Edges: []extract.Edge{edge(page, comp)}}, Options{})
	if c := component(d, "c:src"); c == nil || c.Kind != KindEntry || c.Main {
		t.Errorf("src = %+v, want an entry that is not main", c)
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
