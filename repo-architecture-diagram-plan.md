# Repo → architecture diagram: plan

Import a git repo and generate an architectural diagram of it.

The pipeline has four stages: **acquire → extract → abstract → render**. The
hard part is *abstract*: turning thousands of files into the eight or so boxes
a person would draw.

## 1. Acquire the repo

- Clone with the `git` CLI or **go-git** (pure Go, no `git` needed). Do a
  shallow clone (`--depth 1`) into the app's data folder.
- Also accept a local folder, which needs no clone or credentials.
- **Private repos** need credentials (an SSH key or a token), kept in the OS
  keychain, never in the app's database. Leave them out of the first version.
- **Safety:** the repo is untrusted input. Read its files, but never run its
  code or build scripts. That includes `go build`, `npm install`, `go list`
  with module downloads, and the like.
- **Size:** skip `node_modules`, `vendor`, build output and `.gitignore`d
  paths, and set a file-count limit.

## 2. Extract the structure

Read structure from the files themselves, without building the code.

| Source | What it tells you | How |
|---|---|---|
| Folder tree | Rough modules | walk the files |
| Import statements | Which module depends on which (the graph's edges) | Go: `go/parser` with `ImportsOnly`. Others: **tree-sitter**, or regexes for a first pass |
| Manifests: `go.mod`, `package.json`, `pyproject.toml`, `Cargo.toml` | Languages, packages, external libraries | parse JSON / TOML |
| Infra: `docker-compose.yml`, `Dockerfile`, k8s YAML, `.github/workflows` | Services, databases, queues and how they connect, which is the real "architecture" | parse YAML |
| Entry points: `main.go`, `cmd/*`, `server.ts`, `app.py` | Where execution starts | name patterns |
| Notable imports: `database/sql`, redis, aws-sdk, HTTP routers | External systems | match against a list of known libraries |

The output is a raw graph: nodes are files or packages, edges are imports or
calls.

## 3. Abstract the graph

A raw import graph of a real repo is unreadable. You need to:

- **Collapse** nodes into groups by folder (e.g. everything under
  `internal/stocks` becomes one "stocks" box).
- **Classify** each box: entry point, internal module, shared library,
  external service, datastore.
- **Hide** small helper packages and tests, and drop edges that just repeat a
  longer path.
- **Let the user zoom:** a top-level view of services and modules, and a
  click to see the packages inside one.

**Optional LLM step:** give an LLM the file tree, the manifests, the README
and the abstracted graph, and ask it to name the components, describe what
each does, and group them into layers (UI, API, domain, storage). The code
analysis supplies the facts; the LLM supplies the labels a person would use.
This sends the repo's contents to an outside service, so make it opt-in.

## 4. Render

- **Interactive (recommended):** **React Flow** (`@xyflow/react`) to draw it,
  plus **elkjs** to lay out the boxes, so you can drag, zoom, expand groups
  and click through to files.
- **Export:** **Mermaid** or **D2** text, which you can paste into a README or
  a doc, is easy for an LLM to produce, and is easy to compare between
  commits.
- **Graphviz:** good automatic layout, but static images only.

## Suggested shape

The stack mirrors Whip: a Wails v3 app with a Go backend and a
React/TypeScript frontend, with SQLite for storage. It could also be a CLI
plus a web page.

- **Backend module** (e.g. `internal/repomap`), owning its own storage:
  - Repos, and snapshots keyed by commit SHA, so you can compare how the
    architecture changes over time.
  - API: `Import(urlOrPath)`, `Analyze(repoID)`, `Graph(repoID, level)`.
  - Run analysis in the background and send progress events to the UI.
- **Frontend:** an import form, a progress bar, and a React Flow canvas with a
  side panel showing details of the selected box.
- **Dependencies:**
  - go-git;
  - tree-sitter grammars, if you go beyond Go (the Go bindings need cgo);
  - `@xyflow/react` and `elkjs`;
  - optionally, an LLM API client.

## Build order

1. **First version:** take a local folder or public URL, build Go and
   TypeScript import graphs grouped by folder, and show them in React Flow.
   Test it on a known repo (e.g. Whip).
2. **Manifests and infra files:** add services and datastores as their own
   boxes.
3. **LLM labelling and summaries** (opt-in), plus Mermaid export.
4. **Private repos, more languages** via tree-sitter, and comparing two
   commits.
