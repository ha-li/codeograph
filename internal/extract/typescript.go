package extract

import (
	"context"
	"path"
	"regexp"
	"strings"

	"github.com/ha-li/codeograph/internal/importer"
)

// Patterns for the module specifiers in TypeScript and JavaScript imports.
// This is a first pass with regular expressions, not a parser: it can be
// fooled by import-like text inside strings.
const (
	// Each keyword must start the text or follow a character that cannot
	// precede a keyword in code, so words inside strings, such as the
	// 'import' in type Stage = 'import' | 'extract', are not matched.
	// (Go's regexp has no look-behind, hence the explicit group.)
	keywordStart = `(?:^|[^\w$.'"])`
	// import x from 'm', import { a } from 'm', export * from 'm'
	fromPattern = keywordStart + `from\s*['"]([^'"\n]+)['"]`
	// import 'm' (imported for its side effects)
	bareImportPattern = keywordStart + `import\s*['"]([^'"\n]+)['"]`
	// import('m'), require('m')
	callPattern = keywordStart + `(?:import|require)\s*\(\s*['"]([^'"\n]+)['"]\s*\)`
	// An npm package name: optionally @scope/, then the name. Lenient about
	// case, strict about spaces and punctuation.
	npmNamePattern = `^(?:@[\w.~-]+/)?[\w.~-]+$`
	// /* block comments */ and // line comments that start a line. Each
	// flag is scoped to its branch: with (?s) on the line-comment branch,
	// ".*" would run past the end of the line to the end of the file.
	commentPattern = `(?s:/\*.*?\*/)|(?m:^[ \t]*//[^\n]*)`
)

// nodeBuiltins are Node.js modules that may be imported without "node:".
// They are part of the platform, like Go's standard library, so they are
// left out of the graph.
// tsExtensions are tried, in order, for an import that leaves out a file's
// extension: "./App" for App.tsx.
const tsExtensions = ".ts .tsx .js .jsx .mjs .cjs .mts .cts"

const nodeBuiltins = "assert buffer child_process crypto events fs http https net os path process querystring readline stream string_decoder timers tls url util worker_threads zlib"

// extractTS adds the repository's TypeScript and JavaScript modules and
// their imports to b. A module is a folder of source files.
func extractTS(ctx context.Context, repo *importer.Repo, b *builder) error {
	var files []importer.File
	dirs := map[string]bool{}
	paths := map[string]bool{}
	for _, f := range repo.Files {
		if isTSSource(f.Path) {
			files = append(files, f)
			dirs[path.Dir(f.Path)] = true
			paths[f.Path] = true
		}
	}
	extensions := strings.Fields(tsExtensions)
	if len(files) == 0 {
		return nil
	}

	comments := regexp.MustCompile(commentPattern)
	patterns := []*regexp.Regexp{
		regexp.MustCompile(fromPattern),
		regexp.MustCompile(bareImportPattern),
		regexp.MustCompile(callPattern),
	}
	builtins := map[string]bool{}
	for _, name := range strings.Fields(nodeBuiltins) {
		builtins[name] = true
	}
	npmName := regexp.MustCompile(npmNamePattern)

	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := readSource(repo, f)
		if err != nil {
			b.skipped++
			continue
		}
		b.files[LangTypeScript]++

		dir := path.Dir(f.Path)
		from := b.tsModule(dir, repo.Name)
		from.Files++
		source := &SourceFile{Path: f.Path, Node: from.ID}
		b.sources[f.Path] = source

		src := comments.ReplaceAll(data, nil)
		for _, re := range patterns {
			for _, m := range re.FindAllSubmatch(src, -1) {
				spec := string(m[1])
				if target, ok := resolveRelative(dir, spec, dirs); ok {
					b.edge(from.ID, b.tsModule(target, repo.Name).ID)
					if file, ok := resolveFile(dir, spec, paths, extensions); ok && file != f.Path {
						source.Imports = append(source.Imports, file)
					}
				} else if pkg := npmPackage(spec, builtins); pkg != "" && npmName.MatchString(pkg) {
					b.edge(from.ID, b.node("npm:"+pkg, pkg, "", KindExternal, LangTypeScript).ID)
				}
			}
		}
	}
	return nil
}

// isTSSource reports whether p is a TypeScript or JavaScript source file.
// Type declarations (.d.ts) and minified bundles are left out.
func isTSSource(p string) bool {
	if strings.HasSuffix(p, ".d.ts") || strings.Contains(path.Base(p), ".min.") {
		return false
	}
	switch path.Ext(p) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		return true
	}
	return false
}

// tsModule returns the node for the module in folder dir.
func (b *builder) tsModule(dir, repoName string) *Node {
	return b.node(tsID(dir), displayName(dir, repoName), dir, KindPackage, LangTypeScript)
}

// tsID is the node ID of the TypeScript module in folder dir.
func tsID(dir string) string {
	return "ts:" + dir
}

// isRelative reports whether an import specifier is a relative path.
func isRelative(spec string) bool {
	return strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") || spec == "." || spec == ".."
}

// resolveFile resolves a relative import from folder dir to the source file
// it loads, as bundlers do: the path as written, then with each extension,
// then a ".js" path's TypeScript twin ("./x.js" for x.ts), then the
// folder's index file. It reports false when no source file matches, as
// for a stylesheet.
func resolveFile(dir, spec string, files map[string]bool, extensions []string) (string, bool) {
	if !isRelative(spec) {
		return "", false
	}
	target := path.Join(dir, spec)
	if target == ".." || strings.HasPrefix(target, "../") {
		return "", false
	}
	if files[target] {
		return target, true
	}
	stems := []string{target}
	switch ext := path.Ext(target); ext {
	case ".js", ".jsx", ".mjs", ".cjs":
		stems = append(stems, strings.TrimSuffix(target, ext))
	}
	stems = append(stems, path.Join(target, "index"))
	for _, stem := range stems {
		for _, ext := range extensions {
			if files[stem+ext] {
				return stem + ext, true
			}
		}
	}
	return "", false
}

// resolveRelative resolves a relative import ("./x", "../y") from folder dir
// to the folder it points into. An import of a folder (through its index
// file) resolves to that folder; an import of a file to the file's folder.
// It reports false for imports that are not relative or lead outside the
// repository.
func resolveRelative(dir, spec string, dirs map[string]bool) (string, bool) {
	if !isRelative(spec) {
		return "", false
	}
	target := path.Join(dir, spec)
	if target == ".." || strings.HasPrefix(target, "../") {
		return "", false
	}
	if dirs[target] {
		return target, true
	}
	return path.Dir(target), true
}

// npmPackage returns the package a bare import names: "react" for
// "react-dom/client" gives "react-dom", and "@scope/pkg/sub" gives
// "@scope/pkg". It returns "" for Node built-ins, absolute paths, URLs and
// path aliases such as "@/components" or "~/lib", which need the project's
// bundler settings to resolve.
func npmPackage(spec string, builtins map[string]bool) string {
	if spec == "" || strings.HasPrefix(spec, ".") || strings.HasPrefix(spec, "/") ||
		strings.HasPrefix(spec, "~") || strings.HasPrefix(spec, "#") ||
		strings.HasPrefix(spec, "node:") || strings.Contains(spec, "://") {
		return ""
	}
	parts := strings.Split(spec, "/")
	if strings.HasPrefix(spec, "@") {
		if len(parts) < 2 || parts[0] == "@" || parts[1] == "" {
			return "" // "@/x" is an alias, not a scoped package
		}
		return parts[0] + "/" + parts[1]
	}
	if builtins[parts[0]] {
		return ""
	}
	return parts[0]
}
