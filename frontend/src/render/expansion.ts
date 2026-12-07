// What a frontend component looks like inside: its files, how they import
// each other, and what outside it they use or are used by.
import { Language } from '../../bindings/github.com/ha-li/codeograph/internal/extract';
import { Kind } from '../../bindings/github.com/ha-li/codeograph/internal/simplify';
import type { Component } from '../pipeline';
import { BOX_HEIGHT, clamp, layoutColumns, META_FONT, NAME_FONT, textMeasurer, type PlacedBox } from './layout';

/** A file of the opened component. */
export interface FileBox {
  id: string;
  /** The file's path below the component's folder, without its extension. */
  label: string;
  path: string;
  /** Whether the file is a React component: a .tsx or .jsx file named in PascalCase. */
  react: boolean;
}

/** Another diagram box that the opened component uses or is used by. */
export interface OuterBox {
  id: string;
  component: Component;
  /** "in" for a box that uses the opened component, drawn on the left. */
  side: 'in' | 'out';
}

export interface InnerLink {
  from: string;
  to: string;
  kind: 'import' | 'call';
}

export interface Inside {
  files: FileBox[];
  outer: OuterBox[];
  links: InnerLink[];
}

/** Whether a file is a React component, by the convention of one per file. */
export function isReactFile(path: string): boolean {
  const base = path.slice(path.lastIndexOf('/') + 1);
  return /\.(tsx|jsx)$/.test(base) && /^[A-Z]/.test(base);
}

/** Builds what c looks like inside, from the files of every component. */
export function insideOf(c: Component, components: Component[]): Inside {
  const owner = new Map<string, Component>();
  for (const other of components) {
    for (const s of other.sources) owner.set(s.path, other);
  }
  const fileId = (path: string) => `f:${path}`;
  const dir = commonFolder(c.sources.map((s) => s.path));

  const outer = new Map<string, OuterBox>();
  const links = new Map<string, InnerLink>();
  const link = (from: string, to: string, kind: InnerLink['kind']) => links.set(`${from}>${to}>${kind}`, { from, to, kind });
  const box = (other: Component, side: OuterBox['side']) => {
    const id = `${side}:${other.id}`;
    if (!outer.has(id)) outer.set(id, { id, component: other, side });
    return id;
  };
  const byId = new Map(components.map((x) => [x.id, x]));

  for (const s of c.sources) {
    for (const imp of s.imports) {
      const to = owner.get(imp);
      if (!to) continue;
      link(fileId(s.path), to.id === c.id ? fileId(imp) : box(to, 'out'), 'import');
    }
    for (const call of s.calls) {
      const to = byId.get(call);
      if (to) link(fileId(s.path), box(to, 'out'), 'call');
    }
  }
  // Who imports the opened component's files, and which ones.
  for (const other of components) {
    if (other.id === c.id) continue;
    for (const s of other.sources) {
      for (const imp of s.imports) {
        if (owner.get(imp)?.id === c.id) link(box(other, 'in'), fileId(imp), 'import');
      }
    }
  }

  return {
    files: c.sources.map((s) => ({
      id: fileId(s.path),
      label: s.path.slice(dir.length).replace(/^\//, '').replace(/\.[^./]+$/, ''),
      path: s.path,
      react: isReactFile(s.path),
    })),
    outer: [...outer.values()],
    links: [...links.values()],
  };
}

/** Places the files in columns, with what uses them first and what they use last. */
export async function layoutInside(inside: Inside): Promise<Map<string, PlacedBox>> {
  const measure = textMeasurer();
  const width = (name: string, meta: string) =>
    clamp(Math.max(measure(name, NAME_FONT), measure(meta, META_FONT)) + 32, 100, 260);
  return layoutColumns(
    [
      ...inside.files.map((f) => ({ id: f.id, width: width(f.label, fileMeta(f)), height: BOX_HEIGHT })),
      ...inside.outer.map((o) => ({
        id: o.id,
        width: width(o.component.name, outerMeta(o)),
        height: BOX_HEIGHT,
        column: o.side === 'in' ? 'first' as const : 'last' as const,
      })),
    ],
    inside.links,
  );
}

/** The second line of a file box. */
export function fileMeta(f: FileBox): string {
  return f.react ? 'React component' : f.path.slice(f.path.lastIndexOf('.') + 1) + ' module';
}

/** The second line of a box outside the opened component. */
export function outerMeta(o: OuterBox): string {
  if (o.side === 'in') return 'uses this';
  if (o.component.kind === Kind.KindExternal) return 'library';
  return o.component.languages.includes(Language.LangGo) ? 'Go package' : 'frontend';
}

/** The deepest folder holding every path. */
function commonFolder(paths: string[]): string {
  if (paths.length === 0) return '';
  let parts = paths[0].split('/').slice(0, -1);
  for (const p of paths.slice(1)) {
    const q = p.split('/');
    let i = 0;
    while (i < parts.length && parts[i] === q[i]) i++;
    parts = parts.slice(0, i);
  }
  return parts.join('/');
}
