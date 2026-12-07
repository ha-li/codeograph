package extract

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ha-li/codeograph/internal/importer"
)

// newRepo writes files into a folder and imports it.
func newRepo(t *testing.T, files map[string]string) *importer.Repo {
	t.Helper()
	root := t.TempDir()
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
	repo.Name = "repo"
	return repo
}

// edges returns the graph's edges as "from -> to (imports)" strings, with
// "-calls->" for call edges.
func edges(g *Graph) []string {
	var out []string
	for _, e := range g.Edges {
		arrow := " -> "
		if e.Kind == EdgeCall {
			arrow = " -calls-> "
		}
		out = append(out, e.From+arrow+e.To+" ("+strconv.Itoa(e.Imports)+")")
	}
	return out
}

func node(g *Graph, id string) *Node {
	for i := range g.Nodes {
		if g.Nodes[i].ID == id {
			return &g.Nodes[i]
		}
	}
	return nil
}

func TestExtractGo(t *testing.T) {
	repo := newRepo(t, map[string]string{
		"go.mod": `module example.com/m

go 1.22

require (
	github.com/foo/bar v1.2.3 // indirect
	"example.org/quoted" v0.1.0
)
require golang.org/x/text v0.3.0
`,
		"main.go": `// Command m starts the example. It has a second sentence.
package main

import (
	"fmt"
	"example.com/m/internal/a"
	"github.com/foo/bar/sub/pkg"
	q "example.org/quoted/deep"
)
`,
		"internal/a/a.go": `package a

import "example.com/m/internal/b"
import _ "golang.org/x/text/language"
import "github.com/unlisted/lib/v2/x"
`,
		"internal/a/a2.go":      "package a\n\nimport \"example.com/m/internal/b\"\n",
		"internal/a/a_test.go":  "package a\n\nimport \"example.com/m/internal/c\"\n",
		"internal/b/b.go":       "// Copyright notice, not documentation.\n\n// Package b does the b things.\npackage b\n",
		"internal/b/broken.go":  "package b\n\nimport (\n",
		".github/tools/tool.go": "package tools\n",
		"testdata/x/x.go":       "package x\n",
		"_old/y.go":             "package y\n",
	})

	g, err := Extract(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"go:example.com/m -> go:example.com/m/internal/a (1)",
		"go:example.com/m -> gomod:example.org/quoted (1)",
		"go:example.com/m -> gomod:github.com/foo/bar (1)",
		"go:example.com/m/internal/a -> go:example.com/m/internal/b (2)",
		"go:example.com/m/internal/a -> gomod:github.com/unlisted/lib (1)",
		"go:example.com/m/internal/a -> gomod:golang.org/x/text (1)",
	}
	if got := edges(g); !reflect.DeepEqual(got, want) {
		t.Errorf("edges:\n got  %q\n want %q", got, want)
	}

	if n := node(g, "go:example.com/m"); n == nil || n.Name != "repo" || n.Dir != "." || n.Files != 1 || !n.Main {
		t.Errorf("root package = %+v, want main package repo in . with 1 file", n)
	}
	if n := node(g, "go:example.com/m/internal/a"); n == nil || n.Name != "internal/a" || n.Dir != "internal/a" || n.Main || n.Files != 2 || n.Kind != KindPackage {
		t.Errorf("internal/a = %+v, want 2 files (test file left out)", n)
	}
	for _, id := range []string{"go:example.com/m/.github/tools", "go:example.com/m/testdata/x", "go:example.com/m/_old"} {
		if n := node(g, id); n != nil {
			t.Errorf("%s = %+v, but Go ignores its folder", id, n)
		}
	}
	if n := node(g, "go:example.com/m"); n.Doc != "Command m starts the example." {
		t.Errorf("root doc = %q, want the first sentence", n.Doc)
	}
	if n := node(g, "go:example.com/m/internal/b"); n == nil || n.Doc != "Package b does the b things." {
		t.Errorf("b doc = %+v, want the package comment, not the copyright", n)
	}
	if n := node(g, "go:example.com/m/internal/a"); n.Doc != "" {
		t.Errorf("a doc = %q, want none", n.Doc)
	}
	if n := node(g, "gomod:github.com/foo/bar"); n == nil || n.Kind != KindExternal || n.Files != 0 || n.Dir != "" {
		t.Errorf("external module = %+v", n)
	}
	if node(g, "go:example.com/m/internal/c") != nil {
		t.Error("imports from a test file were included")
	}
	if g.Files[LangGo] != 4 || g.Skipped != 1 {
		t.Errorf("files = %d skipped = %d, want 4 and 1", g.Files[LangGo], g.Skipped)
	}
}

func TestExtractGoNestedModules(t *testing.T) {
	repo := newRepo(t, map[string]string{
		"go.mod":            "module example.com/root\n",
		"main.go":           "package main\n\nimport \"example.com/tools/gen\"\n",
		"tools/go.mod":      "module example.com/tools\n",
		"tools/gen/gen.go":  "package gen\n\nimport \"example.com/root/lib\"\n",
		"lib/lib.go":        "package lib\n",
		"nomod/x/README.md": "",
	})
	g, err := Extract(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"go:example.com/root -> go:example.com/tools/gen (1)",
		"go:example.com/tools/gen -> go:example.com/root/lib (1)",
	}
	if got := edges(g); !reflect.DeepEqual(got, want) {
		t.Errorf("edges:\n got  %q\n want %q", got, want)
	}
	if n := node(g, "go:example.com/tools/gen"); n == nil || n.Name != "tools/gen" || n.Files != 1 {
		t.Errorf("nested module package = %+v", n)
	}
}

func TestExtractTypeScript(t *testing.T) {
	repo := newRepo(t, map[string]string{
		"src/App.tsx": `import React from 'react';
import { createRoot } from "react-dom/client";
import Sidebar from './components/Sidebar';
import { thing } from './util';
import './styles.css';
import type { Foo } from '@scope/pkg/types';
import fs from 'fs';
import path from 'node:path';
import x from '@/alias/x';
// import fake from 'commented-out';
/* import alsoFake from 'block-comment'; */
const lazy = import('./pages/Lazy');
const old = require("lodash/fp");
export { y } from './components';
export type Stage = 'import' | 'extract' | 'render';
myimport('not-a-call');
`,
		"src/util.ts":                "import { esm } from './esm.js';\nexport const thing = 1;\n",
		"src/esm.ts":                 "export const esm = 1;\n",
		"src/components/Sidebar.tsx": "import { thing } from '../util';\nimport '../../outside';\nimport '../../../escape';\n",
		"src/components/index.ts":    "export * from './Sidebar';\n",
		"src/pages/Lazy.jsx":         "export default 1;\n",
		"src/types.d.ts":             "import 'ignored-in-declarations';\n",
		"public/vendor.min.js":       "require('ignored-in-minified');\n",
	})
	g, err := Extract(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"ts:src -> npm:@scope/pkg (1)",
		"ts:src -> npm:lodash (1)",
		"ts:src -> npm:react (1)",
		"ts:src -> npm:react-dom (1)",
		"ts:src -> ts:src/components (2)",
		"ts:src -> ts:src/pages (1)",
		"ts:src/components -> ts:. (1)",
		"ts:src/components -> ts:src (1)",
	}
	if got := edges(g); !reflect.DeepEqual(got, want) {
		t.Errorf("edges:\n got  %q\n want %q", got, want)
	}
	if n := node(g, "ts:src"); n == nil || n.Files != 3 || n.Dir != "src" || n.Language != LangTypeScript {
		t.Errorf("src = %+v, want 3 files", n)
	}
	if n := node(g, "ts:."); n == nil || n.Name != "repo" || n.Files != 0 {
		t.Errorf("root = %+v, want the repo name and no files", n)
	}
	if g.Files[LangTypeScript] != 6 {
		t.Errorf("files = %d, want 6 (no .d.ts, no .min.js)", g.Files[LangTypeScript])
	}

	// Each file's own imports: extension left out, a folder's index file,
	// "./x.js" for x.ts; not stylesheets, libraries or paths outside.
	imports := map[string][]string{}
	for _, f := range g.Sources {
		imports[f.Path] = f.Imports
		if f.Node != "ts:"+path.Dir(f.Path) {
			t.Errorf("%s: node %q, want its folder", f.Path, f.Node)
		}
	}
	wantImports := map[string][]string{
		"src/App.tsx":                {"src/components/Sidebar.tsx", "src/components/index.ts", "src/pages/Lazy.jsx", "src/util.ts"},
		"src/util.ts":                {"src/esm.ts"},
		"src/esm.ts":                 nil,
		"src/components/Sidebar.tsx": {"src/util.ts"},
		"src/components/index.ts":    {"src/components/Sidebar.tsx"},
		"src/pages/Lazy.jsx":         nil,
	}
	if !reflect.DeepEqual(imports, wantImports) {
		t.Errorf("file imports:\n got  %q\n want %q", imports, wantImports)
	}
}

func TestNpmPackage(t *testing.T) {
	builtins := map[string]bool{"fs": true}
	cases := map[string]string{
		"react":            "react",
		"react-dom/client": "react-dom",
		"@scope/pkg":       "@scope/pkg",
		"@scope/pkg/deep":  "@scope/pkg",
		"@/components":     "",
		"@":                "",
		"~/lib":            "",
		"#internal":        "",
		"fs":               "",
		"node:fs":          "",
		"/abs/path":        "",
		"./rel":            "",
		"https://cdn/x.js": "",
	}
	for spec, want := range cases {
		if got := npmPackage(spec, builtins); got != want {
			t.Errorf("npmPackage(%q) = %q, want %q", spec, got, want)
		}
	}
}

func TestExternalGoModule(t *testing.T) {
	requires := []string{"github.com/a/b", "github.com/a/b/v2"}
	cases := map[string]string{
		"github.com/a/b/x":         "github.com/a/b",
		"github.com/a/b/v2/x":      "github.com/a/b/v2",
		"github.com/c/d/e/f":       "github.com/c/d",
		"golang.org/x/net/context": "golang.org/x/net",
		"gopkg.in/yaml.v3":         "gopkg.in/yaml.v3",
		"example.com/single":       "example.com/single",
	}
	for imp, want := range cases {
		if got := externalGoModule(imp, requires); got != want {
			t.Errorf("externalGoModule(%q) = %q, want %q", imp, got, want)
		}
	}
}

func TestExtractCancelled(t *testing.T) {
	repo := newRepo(t, map[string]string{"main.go": "package main\n"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Extract(ctx, repo); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestExtractSkipsLargeFiles(t *testing.T) {
	big := make([]byte, maxFileSize+1)
	copy(big, "package main\n")
	for i := len("package main\n"); i < len(big); i++ {
		big[i] = '\n'
	}
	repo := newRepo(t, map[string]string{"big.go": string(big), "ok.go": "package main\n"})
	g, err := Extract(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if g.Files[LangGo] != 1 || g.Skipped != 1 {
		t.Errorf("files = %d skipped = %d, want 1 and 1", g.Files[LangGo], g.Skipped)
	}
}

func TestExtractNilRepo(t *testing.T) {
	if _, err := Extract(context.Background(), nil); err == nil {
		t.Error("want error for a nil repo")
	}
}

func TestWailsBindings(t *testing.T) {
	const bindings = "frontend/bindings/example.com/m/"
	repo := newRepo(t, map[string]string{
		"go.mod":                                   "module example.com/m\n",
		"main.go":                                  "package main\n\nimport _ \"example.com/m/internal/store\"\n",
		"internal/store/store.go":                  "package store\n",
		"internal/app/app.go":                      "package app\n",
		"internal/app/version/v.go":                "package version\n",
		"frontend/src/App.tsx":                     "import * as Store from '../bindings/example.com/m/internal/store';\nimport { Item } from '../bindings/example.com/m/internal/store/models';\nimport { Version } from '../bindings/example.com/m/internal/app/version';\nimport { Events } from '../bindings/github.com/wailsapp/wails/v3/pkg/events';\nimport { useState } from 'react';\n",
		"frontend/src/pages/Page.tsx":              "import * as Store from '../../bindings/example.com/m/internal/store';\n",
		bindings + "internal/store/index.ts":       "export * from './service';\n",
		bindings + "internal/store/service.ts":     "import { Call } from '@wailsio/runtime';\nimport * as $models from './models';\n",
		bindings + "internal/store/models.ts":      "import { Create } from '@wailsio/runtime';\n",
		bindings + "internal/app/version/index.ts": "import { Call } from '@wailsio/runtime';\n",
		"frontend/bindings/github.com/wailsapp/wails/v3/pkg/events/index.ts": "export const Events = 1;\n",
		// A folder that ends in an import path but is not under bindings/.
		"frontend/src/internal/app/x.ts": "import * as Store from '../../../bindings/example.com/m/internal/store';\n",
	})
	g, err := Extract(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	got := edges(g)
	for _, w := range []string{
		"ts:frontend/src -calls-> go:example.com/m/internal/app/version (1)",
		"ts:frontend/src -calls-> go:example.com/m/internal/store (2)",
		"ts:frontend/src/pages -calls-> go:example.com/m/internal/store (1)",
		"ts:frontend/src/internal/app -calls-> go:example.com/m/internal/store (1)",
		"ts:frontend/src -> npm:react (1)",
		"go:example.com/m -> go:example.com/m/internal/store (1)",
	} {
		if !slices.Contains(got, w) {
			t.Errorf("missing edge %q in %q", w, got)
		}
	}
	for _, e := range got {
		if strings.Contains(e, "bindings") || strings.Contains(e, "@wailsio/runtime") {
			t.Errorf("edge %q involves generated bindings", e)
		}
	}
	for _, n := range g.Nodes {
		if strings.Contains(n.Dir, "bindings") || n.ID == "npm:@wailsio/runtime" {
			t.Errorf("node %q from generated bindings is still in the graph", n.ID)
		}
	}
	if n := node(g, "ts:frontend/src/internal/app"); n == nil || n.Files != 1 {
		t.Errorf("frontend/src/internal/app = %+v, want it kept: it is not under bindings/", n)
	}

	// Per file, bindings imports are calls too, and the bindings' own
	// files are left out.
	files := map[string]SourceFile{}
	for _, f := range g.Sources {
		files[f.Path] = f
	}
	if len(files) != 3 {
		t.Errorf("sources = %v, want the 3 files outside bindings/", g.Sources)
	}
	app := files["frontend/src/App.tsx"]
	if want := []string{"go:example.com/m/internal/app/version", "go:example.com/m/internal/store"}; !reflect.DeepEqual(app.Calls, want) || len(app.Imports) != 0 {
		t.Errorf("App.tsx = %+v, want calls %q and no imports", app, want)
	}
	if page := files["frontend/src/pages/Page.tsx"]; !reflect.DeepEqual(page.Calls, []string{"go:example.com/m/internal/store"}) {
		t.Errorf("Page.tsx = %+v, want a call to store", page)
	}
}

func TestGraphIsSorted(t *testing.T) {
	b := newBuilder()
	for _, id := range []string{"c", "a", "b"} {
		b.node(id, id, id, KindPackage, LangGo)
	}
	b.edge("b", "a")
	b.edge("a", "c")
	b.edge("a", "b")
	b.edge("a", "a") // within a node: not an edge
	g := b.graph()
	var ids []string
	for _, n := range g.Nodes {
		ids = append(ids, n.ID)
	}
	if !sort.StringsAreSorted(ids) {
		t.Errorf("nodes not sorted: %v", ids)
	}
	if got, want := edges(g), []string{"a -> b (1)", "a -> c (1)", "b -> a (1)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("edges = %q, want %q", got, want)
	}
}
