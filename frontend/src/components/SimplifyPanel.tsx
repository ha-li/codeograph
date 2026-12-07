import { useEffect, useRef, useState } from 'react';
import { Stat } from './Stat';
import { SimplifyTile, type Component, type Diagram } from '../../bindings/github.com/ha-li/codeograph/internal/simplify/tile';

interface Props {
  /** Whether the extract stage has produced a graph to simplify. */
  extracted: boolean;
  /** The current diagram, if one has been built. */
  diagram: Diagram | null;
  onSimplified: (diagram: Diagram) => void;
  /** Moves on to the next stage, shown once there is a diagram. */
  onContinue?: () => void;
}

const KIND_SECTIONS: { kind: string; title: string; hint: string }[] = [
  { kind: 'entry', title: 'Entry points', hint: 'Where the program starts.' },
  { kind: 'module', title: 'Modules', hint: 'Parts of the code.' },
  { kind: 'library', title: 'Shared libraries', hint: 'Used by two or more components.' },
  { kind: 'external', title: 'External libraries', hint: 'Code from outside the repository.' },
];

/**
 * The Simplify stage: collapse the extracted packages into components at a
 * chosen detail level. Remount it (with a new key) after each extraction; it
 * builds the automatic diagram when it mounts.
 */
export function SimplifyPanel({ extracted, diagram, onSimplified, onContinue }: Props) {
  const [error, setError] = useState<string | null>(null);
  // Automatic (0) until the user picks a level.
  const [level, setLevel] = useState(0);
  const latest = useRef(0);

  const run = async (depth: number) => {
    const call = ++latest.current;
    setLevel(depth);
    try {
      const result = await SimplifyTile.Simplify(depth);
      // A slower, earlier call must not overwrite a newer one.
      if (call !== latest.current) return;
      if (result) onSimplified(result);
      setError(null);
    } catch (err) {
      if (call === latest.current) setError(err instanceof Error ? err.message : String(err));
    }
  };

  useEffect(() => {
    if (extracted) run(0);
    // Runs once per mount: the parent remounts this panel for each graph.
  }, []);

  if (!extracted) {
    return <p className="page-text">Extract the repository first, then simplify its dependencies into components here.</p>;
  }

  return (
    <div className="simplify-panel">
      {diagram && diagram.maxDepth > 1 && (
        <div className="simplify-head">
          <span className="field-label" id="detail-label">Detail</span>
          <div className="segmented" role="radiogroup" aria-labelledby="detail-label">
            {[0, ...Array.from({ length: diagram.maxDepth }, (_, i) => i + 1)].map((d) => (
              <button
                key={d}
                type="button"
                role="radio"
                aria-checked={level === d}
                className={'segment' + (level === d ? ' is-selected' : '')}
                title={d === 0 ? `Automatic (level ${diagram.depth})` : `${d} folder level${d === 1 ? '' : 's'}`}
                onClick={() => run(d)}
              >
                {d === 0 ? 'Auto' : d}
              </button>
            ))}
          </div>
        </div>
      )}

      {error && <p className="import-error" role="alert">{error}</p>}

      {diagram && onContinue && (diagram.components ?? []).length > 0 && (
        <div className="import-actions">
          <button type="button" className="btn-primary" onClick={onContinue}>Continue to Render</button>
        </div>
      )}
      {diagram && <DiagramView diagram={diagram} />}
    </div>
  );
}

function DiagramView({ diagram }: { diagram: Diagram }) {
  // Go sends [] for empty lists, but the generated types allow null.
  const components = diagram.components ?? [];
  const links = diagram.links ?? [];
  if (components.length === 0) {
    return <p className="page-text extract-empty">There is nothing to simplify: no packages were extracted.</p>;
  }
  const byId = new Map(components.map((c) => [c.id, c]));
  const uses = new Map<string, Uses>();
  for (const l of links) {
    const to = byId.get(l.to);
    if (!to) continue;
    const u = uses.get(l.from) ?? { components: [], libraries: [] };
    (to.kind === 'external' ? u.libraries : u.components).push(to.name);
    uses.set(l.from, u);
  }
  const internal = components.filter((c) => c.kind !== 'external').length;
  const hidden = [
    diagram.redundantLinks > 0 && `${diagram.redundantLinks} redundant ${plural(diagram.redundantLinks, 'link')}`,
    diagram.hiddenExternals > 0 && `${diagram.hiddenExternals} less-used ${plural(diagram.hiddenExternals, 'library', 'libraries')}`,
  ].filter(Boolean);

  return (
    <section className="extract-summary" aria-label="Simplified diagram">
      <dl className="stats">
        <Stat label="Components" value={internal} />
        <Stat label="Links" value={links.length} />
        <Stat label="Libraries" value={components.length - internal} />
      </dl>
      {hidden.length > 0 && <p className="extract-note">Hidden to keep the diagram readable: {hidden.join(' and ')}.</p>}
      {KIND_SECTIONS.map(({ kind, title, hint }) => {
        const items = components.filter((c) => c.kind === kind);
        if (items.length === 0) return null;
        return (
          <div key={kind} className="kind-section">
            <h3 className="kind-title" title={hint}>
              <span className={`kind-dot kind-${kind}`} aria-hidden="true" />
              {title} <span className="chip-count">{items.length}</span>
            </h3>
            <ul className="component-list">
              {items.map((c) => <ComponentRow key={c.id} c={c} uses={uses.get(c.id)} />)}
            </ul>
          </div>
        );
      })}
    </section>
  );
}

/** What a component uses, split into the repository's own and outside code. */
interface Uses {
  components: string[];
  libraries: string[];
}

function ComponentRow({ c, uses }: { c: Component; uses?: Uses }) {
  const packages = c.packages ?? [];
  const detail = c.kind === 'external'
    ? null
    : `${c.files} ${plural(c.files, 'file')} · ${packages.length} ${plural(packages.length, 'package')}`;
  return (
    <li className="component-row" title={packages.length > 0 ? packages.join('\n') : c.name}>
      <span className="component-name">{c.name}</span>
      {detail && <span className="usage-count">{detail}</span>}
      {uses && (
        <span className="component-uses">
          uses {uses.components.join(', ')}
          {uses.components.length > 0 && uses.libraries.length > 0 && ' and '}
          {uses.libraries.length > 0 && (
            <span className="component-libs" title={uses.libraries.join('\n')}>
              {uses.libraries.length} {plural(uses.libraries.length, 'library', 'libraries')}
            </span>
          )}
        </span>
      )}
    </li>
  );
}

function plural(n: number, one: string, many = one + 's'): string {
  return n === 1 ? one : many;
}
