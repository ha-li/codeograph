package extract

import (
	"bufio"
	"bytes"
	"context"
	"go/doc"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/ha-li/codeograph/internal/importer"
)

// goModule is a Go module found in the repository.
type goModule struct {
	// dir is the module's folder, relative to the repository root ("." for
	// the root).
	dir string
	// path is the module path from its go.mod.
	path string
	// requires are the module paths the go.mod requires.
	requires []string
}

// extractGo adds the repository's Go packages and their imports to b.
// A package is a folder of .go files; test files are left out.
func extractGo(ctx context.Context, repo *importer.Repo, b *builder) error {
	modules := findGoModules(repo)
	var requires []string
	for _, m := range modules {
		requires = append(requires, m.requires...)
	}
	fset := token.NewFileSet()
	// Synopsis only needs a Package for its link settings; an empty one
	// gives go doc's plain first sentence.
	synopsis := &doc.Package{}

	for _, f := range repo.Files {
		if !strings.HasSuffix(f.Path, ".go") || strings.HasSuffix(f.Path, "_test.go") || goIgnoresDir(path.Dir(f.Path)) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := readSource(repo, f)
		if err != nil {
			b.skipped++
			continue
		}
		// ParseComments keeps the package comment, which ImportsOnly would
		// otherwise drop.
		file, err := parser.ParseFile(fset, f.Path, data, parser.ImportsOnly|parser.ParseComments)
		if err != nil {
			b.skipped++
			continue
		}
		b.files[LangGo]++

		dir := path.Dir(f.Path)
		from := b.goPackage(modules, dir, repo.Name)
		from.Files++
		if file.Name.Name == "main" {
			from.Main = true
		}
		// A package documents itself in one file; files are read in name
		// order, so the first comment found wins if several have one.
		if from.Doc == "" && file.Doc != nil {
			from.Doc = synopsis.Synopsis(file.Doc.Text())
		}

		for _, spec := range file.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			if m := moduleOf(modules, imp); m != nil {
				rel := strings.TrimPrefix(strings.TrimPrefix(imp, m.path), "/")
				b.edge(from.ID, b.goPackage(modules, path.Join(m.dir, rel), repo.Name).ID)
				continue
			}
			if isGoStdlib(imp) {
				continue
			}
			mod := externalGoModule(imp, requires)
			b.edge(from.ID, b.node("gomod:"+mod, mod, "", KindExternal, LangGo).ID)
		}
	}
	return nil
}

// goIgnoresDir reports whether the Go toolchain ignores folder dir: it, or
// a folder above it, is named testdata or starts with "." or "_".
func goIgnoresDir(dir string) bool {
	if dir == "." {
		return false
	}
	for _, part := range strings.Split(dir, "/") {
		if part == "testdata" || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
			return true
		}
	}
	return false
}

// goPackage returns the node for the package in folder dir (relative to the
// repository root). Packages in a module are identified by import path;
// packages outside any module by folder.
func (b *builder) goPackage(modules []goModule, dir, repoName string) *Node {
	id := "go:./" + dir
	for _, m := range modules { // deepest first, so the nearest go.mod wins
		if rel, ok := relDir(m.dir, dir); ok {
			id = "go:" + path.Join(m.path, rel)
			break
		}
	}
	return b.node(id, displayName(dir, repoName), dir, KindPackage, LangGo)
}

// displayName names a repository folder: its path, or the repository's
// name for the root.
func displayName(dir, repoName string) string {
	if dir == "." {
		return repoName
	}
	return dir
}

// relDir returns dir relative to base, both relative to the repository root
// with "." for the root, and whether dir is base or inside it.
func relDir(base, dir string) (string, bool) {
	switch {
	case dir == base:
		return "", true
	case base == ".":
		return dir, true
	case strings.HasPrefix(dir, base+"/"):
		return dir[len(base)+1:], true
	}
	return "", false
}

// moduleOf returns the repository module that import path imp belongs to,
// or nil if it belongs to none.
func moduleOf(modules []goModule, imp string) *goModule {
	var best *goModule
	for i := range modules {
		m := &modules[i]
		if imp == m.path || strings.HasPrefix(imp, m.path+"/") {
			if best == nil || len(m.path) > len(best.path) {
				best = m
			}
		}
	}
	return best
}

// isGoStdlib reports whether imp is in the standard library: its first
// path element has no dot, as in "fmt" or "net/http".
func isGoStdlib(imp string) bool {
	first, _, _ := strings.Cut(imp, "/")
	return !strings.Contains(first, ".")
}

// externalGoModule maps an import path to the module that provides it: the
// longest go.mod requirement that is a prefix of it, or a guess from the
// path's shape when no go.mod lists it.
func externalGoModule(imp string, requires []string) string {
	best := ""
	for _, r := range requires {
		if (imp == r || strings.HasPrefix(imp, r+"/")) && len(r) > len(best) {
			best = r
		}
	}
	if best != "" {
		return best
	}
	parts := strings.Split(imp, "/")
	n := len(parts)
	switch parts[0] {
	case "github.com", "gitlab.com", "bitbucket.org", "golang.org", "google.golang.org", "go.googlesource.com":
		n = 3
	case "gopkg.in":
		n = 2
	}
	if n > len(parts) {
		n = len(parts)
	}
	return strings.Join(parts[:n], "/")
}

// findGoModules reads every go.mod in the repository, nearest-first: the
// deepest folders come first so the nearest go.mod above a file wins.
func findGoModules(repo *importer.Repo) []goModule {
	var modules []goModule
	for _, f := range repo.Files {
		if path.Base(f.Path) != "go.mod" {
			continue
		}
		data, err := readSource(repo, f)
		if err != nil {
			continue
		}
		modPath, requires := parseGoMod(data)
		if modPath == "" {
			continue
		}
		modules = append(modules, goModule{dir: path.Dir(f.Path), path: modPath, requires: requires})
	}
	sort.Slice(modules, func(i, j int) bool {
		if len(modules[i].dir) != len(modules[j].dir) {
			return len(modules[i].dir) > len(modules[j].dir)
		}
		return modules[i].dir < modules[j].dir
	})
	return modules
}

// parseGoMod reads the module path and required module paths from a go.mod
// file. It understands the subset of the format it needs: module and
// require lines, including require blocks.
func parseGoMod(data []byte) (module string, requires []string) {
	inRequire := false
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch {
		case inRequire:
			if fields[0] == ")" {
				inRequire = false
				continue
			}
			requires = append(requires, unquoteMod(fields[0]))
		case fields[0] == "module" && len(fields) >= 2:
			module = unquoteMod(fields[1])
		case fields[0] == "require" && len(fields) >= 2:
			if fields[1] == "(" {
				inRequire = true
				continue
			}
			requires = append(requires, unquoteMod(fields[1]))
		}
	}
	return module, requires
}

// unquoteMod removes the quotes go.mod allows around a module path.
func unquoteMod(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s
}
