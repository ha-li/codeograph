package tile

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ha-li/codeograph/internal/extract"
	"github.com/ha-li/codeograph/internal/importer"
)

func TestSummarize(t *testing.T) {
	g := &extract.Graph{
		Nodes: []extract.Node{
			{ID: "go:m", Name: "m", Kind: extract.KindPackage, Language: extract.LangGo},
			{ID: "go:m/a", Name: "a", Kind: extract.KindPackage, Language: extract.LangGo},
			{ID: "go:m/b", Name: "b", Kind: extract.KindPackage, Language: extract.LangGo},
			{ID: "gomod:x", Name: "x", Kind: extract.KindExternal, Language: extract.LangGo},
			{ID: "npm:react", Name: "react", Kind: extract.KindExternal, Language: extract.LangTypeScript},
		},
		Edges: []extract.Edge{
			{From: "go:m", To: "go:m/a", Imports: 3},
			{From: "go:m", To: "go:m/b", Imports: 1},
			{From: "go:m/a", To: "go:m/b", Imports: 1},
			{From: "go:m/a", To: "gomod:x", Imports: 1},
			{From: "go:m/b", To: "gomod:x", Imports: 2},
		},
		Files:   map[extract.Language]int{extract.LangGo: 5, extract.LangTypeScript: 9},
		Skipped: 2,
	}
	got := Summarize(g)
	want := &Summary{
		Packages:     3,
		Dependencies: 3,
		Externals:    2,
		Languages:    []LanguageCount{{"typescript", 9}, {"go", 5}},
		MostUsed:     []Usage{{"b", "go", 2}, {"a", "go", 1}},
		TopExternals: []Usage{{"x", "go", 2}},
		Skipped:      2,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Summarize =\n%+v\nwant\n%+v", got, want)
	}
}

func TestRankKeepsTopN(t *testing.T) {
	var us []Usage
	for i := 0; i < topN+3; i++ {
		us = append(us, Usage{Name: string(rune('a' + i)), UsedBy: i})
	}
	got := rank(us)
	if len(got) != topN || got[0].UsedBy != topN+2 {
		t.Errorf("rank kept %d, first %+v", len(got), got[0])
	}
}

func TestExtractWithoutRepo(t *testing.T) {
	tile, _ := New(nil)
	if _, err := tile.Extract(context.Background()); err == nil || !strings.Contains(err.Error(), "import a repository first") {
		t.Errorf("err = %v, want import-first", err)
	}
}

func TestExtractUsesRepoFromSetter(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod":     "module example.com/m\n",
		"main.go":    "package main\n\nimport \"example.com/m/lib\"\n",
		"lib/lib.go": "package lib\n",
		"web/app.ts": "import React from 'react';\n",
	}
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := importer.New(t.TempDir(), importer.Options{}).ImportFolder(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}

	var got []*extract.Graph
	tile, setRepo := New(func(g *extract.Graph) { got = append(got, g) })
	setRepo(repo)
	sum, err := tile.Extract(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != nil || got[1] == nil || len(got[1].Nodes) != 4 {
		t.Errorf("onExtract got %v, want nil on the new repo, then its graph", got)
	}
	if sum.Packages != 3 || sum.Dependencies != 1 || sum.Externals != 1 {
		t.Errorf("summary = %+v, want 3 packages, 1 dependency, 1 external", sum)
	}
	if len(sum.MostUsed) != 1 || sum.MostUsed[0].Name != "lib" {
		t.Errorf("most used = %+v, want lib", sum.MostUsed)
	}
}

func TestOneExtractionAtATime(t *testing.T) {
	tile, _ := New(nil)
	tile.running.Lock()
	defer tile.running.Unlock()
	if _, err := tile.Extract(context.Background()); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Errorf("err = %v, want already-running", err)
	}
}
