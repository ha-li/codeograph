import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Background,
  Controls,
  Handle,
  MarkerType,
  Position,
  ReactFlow,
  type Edge,
  type Node,
  type NodeProps,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import type { Component, Diagram } from '../../bindings/github.com/ha-li/codeograph/internal/simplify/tile';
import { BOX_HEIGHT, boxMeta, layoutDiagram, type PlacedBox } from '../render/layout';

interface Props {
  /** The simplified diagram to draw, or null before Simplify has run. */
  diagram: Diagram | null;
  /** Called once the diagram is laid out and drawn. */
  onRendered: () => void;
}

const KINDS: { kind: string; label: string }[] = [
  { kind: 'entry', label: 'Entry point' },
  { kind: 'module', label: 'Module' },
  { kind: 'library', label: 'Shared library' },
  { kind: 'external', label: 'External library' },
];

type BoxData = { component: Component; dimmed: boolean; selected: boolean };
type BoxNode = Node<BoxData, 'box'>;

const nodeTypes = { box: ComponentBox };

/**
 * The Render stage: lay out the simplified diagram and draw it. Click a box
 * to see what it contains and how it connects.
 */
export function RenderPanel({ diagram, onRendered }: Props) {
  const [boxes, setBoxes] = useState<Map<string, PlacedBox> | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  // Through a ref, so a new callback from the parent doesn't redo the layout.
  const rendered = useRef(onRendered);
  rendered.current = onRendered;

  useEffect(() => {
    if (!diagram) return;
    let current = true;
    setBoxes(null);
    setSelected(null);
    layoutDiagram(diagram).then(
      (placed) => {
        if (!current) return;
        setBoxes(placed);
        setError(null);
        rendered.current();
      },
      (err) => { if (current) setError(err instanceof Error ? err.message : String(err)); },
    );
    return () => { current = false; };
  }, [diagram]);

  // Go sends [] for empty lists, but the generated types allow null.
  const components = useMemo(() => diagram?.components ?? [], [diagram]);
  const links = useMemo(() => diagram?.links ?? [], [diagram]);
  const byId = useMemo(() => new Map(components.map((c) => [c.id, c])), [components]);

  // The selected box and the boxes it links to stay bright; the rest dim.
  const related = useMemo(() => {
    if (!selected) return null;
    const ids = new Set([selected]);
    for (const l of links) {
      if (l.from === selected) ids.add(l.to);
      if (l.to === selected) ids.add(l.from);
    }
    return ids;
  }, [selected, links]);

  const nodes: BoxNode[] = useMemo(() => {
    if (!boxes) return [];
    return components.flatMap((c) => {
      const b = boxes.get(c.id);
      if (!b) return [];
      return [{
        id: c.id,
        type: 'box' as const,
        position: { x: b.x, y: b.y },
        width: b.width,
        height: b.height,
        data: { component: c, dimmed: related !== null && !related.has(c.id), selected: c.id === selected },
        draggable: true,
        connectable: false,
      }];
    });
  }, [boxes, components, related, selected]);

  const edges: Edge[] = useMemo(() => {
    const maxImports = Math.max(1, ...links.map((l) => l.imports));
    return links.map((l, i) => {
      const external = byId.get(l.to)?.kind === 'external';
      const active = selected !== null && (l.from === selected || l.to === selected);
      const dimmed = selected !== null && !active;
      const color = active ? 'var(--accent)' : external ? '#9aaab0' : '#5b7f8a';
      return {
        id: `e${i}`,
        source: l.from,
        target: l.to,
        // Thicker for links made of more import statements.
        style: {
          stroke: color,
          strokeWidth: 1 + 2 * Math.sqrt(l.imports / maxImports),
          strokeDasharray: external ? '4 3' : undefined,
          opacity: dimmed ? 0.12 : 1,
        },
        markerEnd: { type: MarkerType.ArrowClosed, color, width: 16, height: 16 },
        zIndex: active ? 1 : 0,
      };
    });
  }, [links, byId, selected]);

  if (!diagram) {
    return <p className="page-text">Simplify the repository first, then its architecture diagram is drawn here.</p>;
  }
  if (components.length === 0) {
    return <p className="page-text">There is nothing to draw: the diagram has no components.</p>;
  }

  const chosen = selected ? byId.get(selected) : undefined;

  return (
    <div className="render-panel">
      {error && <p className="import-error" role="alert">Could not lay out the diagram: {error}</p>}
      <div className="render-canvas">
        {boxes ? (
          <ReactFlow
            nodes={nodes}
            edges={edges}
            nodeTypes={nodeTypes}
            // The app has no dark theme; don't follow the system's.
            forceColorMode="light"
            fitView
            fitViewOptions={{ padding: 0.15 }}
            minZoom={0.1}
            maxZoom={2}
            nodesConnectable={false}
            edgesFocusable={false}
            onNodeClick={(_, n) => setSelected((s) => (s === n.id ? null : n.id))}
            onPaneClick={() => setSelected(null)}
          >
            <Background gap={20} size={1} color="rgba(20, 44, 52, 0.12)" />
            <Controls showInteractive={false} />
          </ReactFlow>
        ) : (
          !error && (
            <span className="import-running render-wait" role="status">
              <span className="spinner" aria-hidden="true" />
              Laying out the diagram…
            </span>
          )
        )}
        <ul className="render-legend" aria-label="Legend">
          {KINDS.map(({ kind, label }) => (
            <li key={kind}><span className={`kind-dot kind-${kind}`} aria-hidden="true" />{label}</li>
          ))}
        </ul>
        {chosen && <Details c={chosen} diagram={diagram} byId={byId} onClose={() => setSelected(null)} />}
      </div>
      <p className="extract-note">
        Click a box to see its packages and links. Drag boxes to rearrange them; scroll or pinch to zoom.
      </p>
    </div>
  );
}

function ComponentBox({ data }: NodeProps<BoxNode>) {
  const { component: c, dimmed, selected } = data;
  return (
    <div
      className={`arch-box box-${c.kind}${dimmed ? ' is-dimmed' : ''}${selected ? ' is-selected' : ''}`}
      style={{ height: BOX_HEIGHT }}
      title={c.name}
    >
      <Handle type="target" position={Position.Left} className="arch-handle" isConnectable={false} />
      <span className="arch-name">{c.name}</span>
      <span className="arch-meta">{boxMeta(c.kind, c.files)}</span>
      <Handle type="source" position={Position.Right} className="arch-handle" isConnectable={false} />
    </div>
  );
}

interface DetailsProps {
  c: Component;
  diagram: Diagram;
  byId: Map<string, Component>;
  onClose: () => void;
}

function Details({ c, diagram, byId, onClose }: DetailsProps) {
  const links = diagram.links ?? [];
  const name = (id: string) => byId.get(id)?.name ?? id;
  const uses = links.filter((l) => l.from === c.id).map((l) => name(l.to)).sort();
  const usedBy = links.filter((l) => l.to === c.id).map((l) => name(l.from)).sort();
  const packages = c.packages ?? [];
  const kind = KINDS.find((k) => k.kind === c.kind)?.label ?? c.kind;

  return (
    <aside className="render-details" aria-label={`${c.name} details`}>
      <div className="details-head">
        <span className={`kind-dot kind-${c.kind}`} aria-hidden="true" />
        <h3 className="details-name">{c.name}</h3>
        <button type="button" className="details-close" aria-label="Close details" onClick={onClose}>×</button>
      </div>
      <p className="details-kind">
        {kind}
        {c.kind !== 'external' && ` · ${c.files} ${c.files === 1 ? 'file' : 'files'}`}
        {(c.languages ?? []).length > 0 && ` · ${(c.languages ?? []).map(languageName).join(', ')}`}
      </p>
      <DetailList title="Packages" items={packages} />
      <DetailList title="Uses" items={uses} />
      <DetailList title="Used by" items={usedBy} />
      {links.length > 0 && uses.length + usedBy.length === 0 && (
        <p className="details-empty">Not linked to any other box at this detail level.</p>
      )}
    </aside>
  );
}

function DetailList({ title, items }: { title: string; items: string[] }) {
  if (items.length === 0) return null;
  return (
    <div className="details-section">
      <span className="count-title">{title} <span className="chip-count">{items.length}</span></span>
      <ul className="details-list">
        {items.map((it) => <li key={it}>{it}</li>)}
      </ul>
    </div>
  );
}

function languageName(l: string): string {
  return l === 'go' ? 'Go' : l === 'typescript' ? 'TypeScript / JavaScript' : l;
}
