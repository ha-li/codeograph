// Words and names shown for the pipeline's data, in one place.
import { EdgeKind, Language } from '../bindings/github.com/ha-li/codeograph/internal/extract';
import { Kind } from '../bindings/github.com/ha-li/codeograph/internal/simplify';

/** The roles a diagram component can have, in display order. */
export const KINDS = [
  { kind: Kind.KindEntry, label: 'Entry point', title: 'Entry points', hint: 'Where the program starts.' },
  { kind: Kind.KindModule, label: 'Module', title: 'Modules', hint: 'Parts of the code.' },
  { kind: Kind.KindLibrary, label: 'Shared library', title: 'Shared libraries', hint: 'Used by two or more components.' },
  { kind: Kind.KindExternal, label: 'External library', title: 'External libraries', hint: 'Code from outside the repository.' },
] as const;

/** How a link in the diagram can join two boxes, in legend order. */
export const LINKS = [
  { kind: 'import', label: 'Imports', hint: 'Code that imports other code.' },
  { kind: 'call', label: 'Calls', hint: 'The frontend calling a Go package while the app runs, through its Wails bindings.' },
  { kind: 'start', label: 'Starts', hint: 'A program and the code it starts.' },
] as const;

export type LinkStyle = (typeof LINKS)[number]['kind'];

/**
 * How a link is drawn: a call, a program starting the code it imports, or
 * a plain import.
 */
export function linkStyle(kind: EdgeKind, from: { main: boolean } | undefined): LinkStyle {
  if (kind === EdgeKind.EdgeCall) return 'call';
  return from?.main ? 'start' : 'import';
}

/** The display name of a component role, such as "Shared library". */
export function kindLabel(kind: Kind): string {
  return KINDS.find((k) => k.kind === kind)?.label ?? kind;
}

/** Whether a component is an outside library rather than part of the repository. */
export function isExternal(c: { kind: Kind }): boolean {
  return c.kind === Kind.KindExternal;
}

/** The display name of a language, such as "Go". */
export function languageName(language: Language): string {
  switch (language) {
    case Language.LangGo: return 'Go';
    case Language.LangTypeScript: return 'TypeScript / JavaScript';
  }
  return language;
}

/** The singular or plural word for a count: plural(2, 'file') is "files". */
export function plural(n: number, one: string, many = one + 's'): string {
  return n === 1 ? one : many;
}

/** A count and its word: count(1, 'file') is "1 file". */
export function count(n: number, one: string, many = one + 's'): string {
  return `${n.toLocaleString()} ${plural(n, one, many)}`;
}

/** The message to show for a failed call. */
export function errorMessage(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  return String(err);
}

/** Whether a component is frontend code: it has source files to open. */
export function isFrontend(c: { sources: unknown[] }): boolean {
  return c.sources.length > 0;
}

/** The badge on a program, if the component is one. */
export interface EntryMark {
  /** Shown on the box: "main" or "tool". */
  label: string;
  /** What the badge means. */
  meaning: string;
}

/**
 * Marks a program: "main" for a component holding a Go main package, "tool"
 * for a program that supports the others, such as a build script under
 * cmd/. Other entry points, such as a frontend, are shown by their colour.
 */
export function entryMark(c: { main: boolean; tool: boolean }): EntryMark | null {
  if (c.tool) {
    return { label: 'tool', meaning: 'Tool: a Go program under cmd/ that supports the app, such as a build script, rather than being the app.' };
  }
  if (c.main) {
    return { label: 'main', meaning: 'Program entry point: holds a Go package main, where a program starts.' };
  }
  return null;
}

/**
 * What a component does: the first sentence of its package documentation,
 * or, without one, what can be said from its role.
 */
export function describe(c: { kind: Kind; main: boolean; doc: string; languages: Language[] }): string {
  if (c.doc) return c.doc;
  if (isExternal(c)) return 'A library from outside the repository.';
  if (!c.languages.includes(Language.LangGo)) {
    return 'No description: TypeScript and JavaScript have no package comment to read one from.';
  }
  if (c.main) return 'A program. Its package main has no documentation comment to describe it.';
  return 'No description: its package has no documentation comment.';
}
