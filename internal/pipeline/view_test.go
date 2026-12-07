package pipeline

import (
	"reflect"
	"testing"

	"github.com/ha-li/codeograph/internal/extract"
	"github.com/ha-li/codeograph/internal/importer"
	"github.com/ha-li/codeograph/internal/simplify"
)

func TestSummarizeRepo(t *testing.T) {
	files := []importer.File{
		{Path: "main.go", Size: 10},
		{Path: "Makefile", Size: 5},
		{Path: "internal/a/a.go", Size: 1},
		{Path: "internal/b/b.go", Size: 1},
		{Path: "frontend/src/App.tsx", Size: 1},
		{Path: "frontend/.gitignore", Size: 1},
	}
	got := summarizeRepo(importer.NewRepo("r", "/src/r", "/src/r", files, nil))
	want := &RepoSummary{
		Name:       "r",
		Source:     "/src/r",
		FileCount:  6,
		TotalBytes: 19,
		TopFolders: []Count{{"frontend", 2}, {"internal", 2}},
		FileTypes:  []Count{{".go", 3}, {".gitignore", 1}, {".tsx", 1}, {"Makefile", 1}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("summarizeRepo =\n%+v\nwant\n%+v", got, want)
	}
}

func TestSummarizeGraph(t *testing.T) {
	g := &extract.Graph{
		Nodes: []extract.Node{
			{ID: "go:m", Name: "m", Kind: extract.KindPackage, Language: extract.LangGo},
			{ID: "go:m/a", Name: "a", Kind: extract.KindPackage, Language: extract.LangGo},
			{ID: "go:m/b", Name: "b", Kind: extract.KindPackage, Language: extract.LangGo},
			{ID: "gomod:x", Name: "x", Kind: extract.KindExternal, Language: extract.LangGo},
			{ID: "npm:react", Name: "react", Kind: extract.KindExternal, Language: extract.LangTypeScript},
			{ID: "ts:web", Name: "web", Kind: extract.KindPackage, Language: extract.LangTypeScript},
		},
		Edges: []extract.Edge{
			{From: "go:m", To: "go:m/a", Imports: 3},
			{From: "go:m", To: "go:m/b", Imports: 1},
			{From: "go:m/a", To: "go:m/b", Imports: 1},
			{From: "go:m/a", To: "gomod:x", Imports: 1},
			{From: "go:m/b", To: "gomod:x", Imports: 2},
			// A call is not an import: it counts apart and ranks nothing.
			{From: "ts:web", To: "go:m/a", Kind: extract.EdgeCall, Imports: 4},
		},
		Files:   map[extract.Language]int{extract.LangGo: 5, extract.LangTypeScript: 9},
		Skipped: 2,
	}
	got := summarizeGraph(g)
	want := &ExtractSummary{
		Packages:     4,
		Dependencies: 3,
		Calls:        1,
		Externals:    2,
		Languages:    []LanguageCount{{extract.LangTypeScript, 9}, {extract.LangGo, 5}},
		MostUsed:     []Usage{{"b", extract.LangGo, 2}, {"a", extract.LangGo, 1}},
		TopExternals: []Usage{{"x", extract.LangGo, 2}},
		Skipped:      2,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("summarizeGraph =\n%+v\nwant\n%+v", got, want)
	}
}

func TestSummarizeEmptyGraphHasEmptyLists(t *testing.T) {
	got := summarizeGraph(&extract.Graph{Files: map[extract.Language]int{}})
	if got.Languages == nil || got.MostUsed == nil || got.TopExternals == nil {
		t.Errorf("empty summary has nil lists: %+v", got)
	}
}

func TestTopLimitsAndOrders(t *testing.T) {
	got := counts(map[string]int{"a": 1, "b": 5, "c": 5, "d": 2, "e": 3, "f": 4, "g": 1}, 5)
	want := []Count{{"b", 5}, {"c", 5}, {"f", 4}, {"e", 3}, {"d", 2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("counts = %v, want %v", got, want)
	}
}

func TestViewDiagram(t *testing.T) {
	d := &simplify.Diagram{
		Depth:    1,
		MaxDepth: 2,
		Components: []simplify.Component{
			{ID: "c:a", Name: "a", Kind: simplify.KindEntry, Files: 2, Main: true, Tool: true, Doc: "Command a runs."},
			{ID: "c:ui", Name: "ui", Kind: simplify.KindEntry, Files: 1, Sources: []simplify.Source{{Path: "ui/App.tsx", Calls: []string{"c:a"}}}},
			{ID: "gomod:x", Name: "x", Kind: simplify.KindExternal},
		},
		Links:           []simplify.Link{{From: "c:a", To: "gomod:x", Kind: extract.EdgeImport, Imports: 3}},
		RedundantLinks:  1,
		HiddenExternals: 4,
	}
	got := viewDiagram(d, 0)
	want := &Diagram{
		Detail:   0,
		Depth:    1,
		MaxDepth: 2,
		Components: []Component{
			{ID: "c:a", Name: "a", Kind: simplify.KindEntry, Languages: []extract.Language{}, Packages: []string{}, Files: 2, Main: true, Tool: true, Doc: "Command a runs.", Sources: []Source{}, Members: []string{}},
			{ID: "c:ui", Name: "ui", Kind: simplify.KindEntry, Languages: []extract.Language{}, Packages: []string{}, Files: 1, Sources: []Source{{Path: "ui/App.tsx", Imports: []string{}, Calls: []string{"c:a"}}}, Members: []string{}},
			{ID: "gomod:x", Name: "x", Kind: simplify.KindExternal, Languages: []extract.Language{}, Packages: []string{}, Sources: []Source{}, Members: []string{}},
		},
		Links:           []Link{{From: "c:a", To: "gomod:x", Kind: extract.EdgeImport, Imports: 3}},
		RedundantLinks:  1,
		HiddenExternals: 4,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("viewDiagram =\n%+v\nwant\n%+v", got, want)
	}
	if empty := viewDiagram(&simplify.Diagram{}, 2); empty.Components == nil || empty.Links == nil || empty.Detail != 2 {
		t.Errorf("empty diagram = %+v, want [] lists and detail 2", empty)
	}
}
