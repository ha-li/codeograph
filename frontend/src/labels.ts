// Words and names shown for the pipeline's data, in one place.
import { Language } from '../bindings/github.com/ha-li/codeograph/internal/extract';
import { Kind } from '../bindings/github.com/ha-li/codeograph/internal/simplify';

/** The roles a diagram component can have, in display order. */
export const KINDS = [
  { kind: Kind.KindEntry, label: 'Entry point', title: 'Entry points', hint: 'Where the program starts.' },
  { kind: Kind.KindModule, label: 'Module', title: 'Modules', hint: 'Parts of the code.' },
  { kind: Kind.KindLibrary, label: 'Shared library', title: 'Shared libraries', hint: 'Used by two or more components.' },
  { kind: Kind.KindExternal, label: 'External library', title: 'External libraries', hint: 'Code from outside the repository.' },
] as const;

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
