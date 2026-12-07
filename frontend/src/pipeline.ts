// The pipeline's data as the frontend uses it: the Go session's Snapshot,
// with lists that are never null. Go always sends [] for an empty list, but
// the generated types allow null; normalize turns that into a type
// guarantee here, once, instead of `?? []` wherever a list is read.
import type * as go from '../bindings/github.com/ha-li/codeograph/internal/pipeline';

/** T with every list field present ([] rather than null). */
type Present<T> = { [K in keyof T]: NonNullable<T[K]> };

export type RepoSummary = Present<go.RepoSummary>;
export type ExtractSummary = Present<go.ExtractSummary>;
export type Usage = go.Usage;
export type Component = Present<go.Component>;
export type Link = go.Link;
export type Diagram = Omit<Present<go.Diagram>, 'components'> & { components: Component[] };

export interface Snapshot {
  /** Goes up with every change; a lower one is out of date. */
  revision: number;
  repo: RepoSummary | null;
  extract: ExtractSummary | null;
  diagram: Diagram | null;
}

/** Converts a snapshot from Go, replacing any null list with []. */
export function normalize(s: go.Snapshot): Snapshot {
  return {
    revision: s.revision,
    repo: s.repo && {
      ...s.repo,
      topFolders: s.repo.topFolders ?? [],
      fileTypes: s.repo.fileTypes ?? [],
    },
    extract: s.extract && {
      ...s.extract,
      languages: s.extract.languages ?? [],
      mostUsed: s.extract.mostUsed ?? [],
      topExternals: s.extract.topExternals ?? [],
    },
    diagram: s.diagram && {
      ...s.diagram,
      links: s.diagram.links ?? [],
      components: (s.diagram.components ?? []).map((c) => ({
        ...c,
        languages: c.languages ?? [],
        packages: c.packages ?? [],
      })),
    },
  };
}
