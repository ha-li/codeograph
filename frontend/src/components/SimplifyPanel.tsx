import { Stat } from './Stat';
import { EdgeKind } from '../../bindings/github.com/ha-li/codeograph/internal/extract';
import { count, isExternal, KINDS } from '../labels';
import type { Component, Diagram } from '../pipeline';

interface Props {
  /** The simplified graph, once the repository is extracted. */
  diagram: Diagram | null;
  /** The detail level is being changed. */
  running: boolean;
  /** Another step is running, so the detail level cannot change. */
  busy: boolean;
  /** Why the last change of detail level failed, if it did. */
  error: { message: string } | null;
  onSetDetail: (detail: number) => void;
  /** Moves on to the next stage, shown once there is something to draw. */
  onContinue: () => void;
}

/**
 * The Simplify stage: the extracted packages collapsed into components at a
 * detail level. The diagram is built when the repository is extracted; this
 * panel changes its detail level.
 */
export function SimplifyPanel({ diagram, running, busy, error, onSetDetail, onContinue }: Props) {
  if (!diagram) {
    return <p className="page-text">Extract the repository first, then simplify its dependencies into components here.</p>;
  }

  return (
    <div className="simplify-panel">
      {diagram.maxDepth > 1 && (
        <div className="simplify-head">
          <span className="field-label" id="detail-label">Detail</span>
          <div className="segmented" role="radiogroup" aria-labelledby="detail-label">
            {[0, ...Array.from({ length: diagram.maxDepth }, (_, i) => i + 1)].map((d) => (
              <button
                key={d}
                type="button"
                role="radio"
                aria-checked={diagram.detail === d}
                className={'segment' + (diagram.detail === d ? ' is-selected' : '')}
                title={d === 0 ? `Automatic (level ${diagram.depth})` : count(d, 'folder level')}
                disabled={busy || running}
                onClick={() => onSetDetail(d)}
              >
                {d === 0 ? 'Auto' : d}
              </button>
            ))}
          </div>
        </div>
      )}

      {error && <p className="import-error" role="alert">{error.message}</p>}

      {diagram.components.length > 0 && (
        <div className="import-actions">
          <button type="button" className="btn-primary" onClick={onContinue}>Continue to Render</button>
        </div>
      )}
      <DiagramView diagram={diagram} />
    </div>
  );
}

function DiagramView({ diagram }: { diagram: Diagram }) {
  const { components, links } = diagram;
  if (components.length === 0) {
    return <p className="page-text extract-empty">There is nothing to simplify: no packages were extracted.</p>;
  }
  const byId = new Map(components.map((c) => [c.id, c]));
  const uses = new Map<string, Uses>();
  for (const l of links) {
    const to = byId.get(l.to);
    if (!to) continue;
    const u = uses.get(l.from) ?? { components: [], calls: [], libraries: [] };
    (l.kind === EdgeKind.EdgeCall ? u.calls : isExternal(to) ? u.libraries : u.components).push(to.name);
    uses.set(l.from, u);
  }
  const internal = components.filter((c) => !isExternal(c)).length;
  const hidden = [
    diagram.redundantLinks > 0 && count(diagram.redundantLinks, 'redundant link'),
    diagram.hiddenExternals > 0 && count(diagram.hiddenExternals, 'less-used library', 'less-used libraries'),
  ].filter(Boolean);

  return (
    <section className="extract-summary" aria-label="Simplified diagram">
      <dl className="stats">
        <Stat label="Components" value={internal} />
        <Stat label="Links" value={links.length} />
        <Stat label="Libraries" value={components.length - internal} />
      </dl>
      {hidden.length > 0 && <p className="extract-note">Hidden to keep the diagram readable: {hidden.join(' and ')}.</p>}
      {KINDS.map(({ kind, title, hint }) => {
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

/**
 * What a component uses, split into the repository's own code it imports,
 * the Go packages it calls from the frontend, and outside code.
 */
interface Uses {
  components: string[];
  calls: string[];
  libraries: string[];
}

function ComponentRow({ c, uses }: { c: Component; uses?: Uses }) {
  const { packages } = c;
  const detail = isExternal(c) ? null : `${count(c.files, 'file')} · ${count(packages.length, 'package')}`;
  return (
    <li className="component-row" title={packages.length > 0 ? packages.join('\n') : c.name}>
      <span className="component-name">{c.name}</span>
      {detail && <span className="usage-count">{detail}</span>}
      {uses && (
        <span className="component-uses">
          {uses.calls.length > 0 && `calls ${uses.calls.join(', ')}`}
          {uses.calls.length > 0 && uses.components.length + uses.libraries.length > 0 && '; '}
          {uses.components.length + uses.libraries.length > 0 && 'uses '}
          {uses.components.join(', ')}
          {uses.components.length > 0 && uses.libraries.length > 0 && ' and '}
          {uses.libraries.length > 0 && (
            <span className="component-libs" title={uses.libraries.join('\n')}>
              {count(uses.libraries.length, 'library', 'libraries')}
            </span>
          )}
        </span>
      )}
    </li>
  );
}
