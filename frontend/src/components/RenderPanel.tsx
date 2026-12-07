import { useEffect, useMemo, useRef, useState, type CSSProperties, type MouseEvent } from 'react';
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
  type OnNodesChange,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import type { Component, Diagram, Positions } from '../pipeline';
import { EdgeKind } from '../../bindings/github.com/ha-li/codeograph/internal/extract';
import { Kind } from '../../bindings/github.com/ha-li/codeograph/internal/simplify';
import { count, describe, entryMark, errorMessage, isExternal, kindLabel, KINDS, languageName, isFrontend, LINKS, linkStyle } from '../labels';
import { EXTERNAL_COLOR, LINK_COLORS } from '../render/colors';
import { ComponentInside } from './ComponentInside';
import { BOX_HEIGHT, boxMeta, drawnDiagram, inProgramsLane, layoutDiagram, PROGRAM_HEIGHT, type PlacedBox } from '../render/layout';

interface Props {
  /** The simplified diagram to draw, or null before Simplify has run. */
  diagram: Diagram | null;
  /** Where the user put boxes, by component ID. */
  positions: Positions;
  /** Called once the diagram is laid out and drawn. */
  onRendered: () => void;
  /** An edit (merge, split, reset) is being made. */
  editing: boolean;
  /** Another step is running, so the drawing cannot be edited. */
  busy: boolean;
  /** Why the last edit failed, if it did. */
  error: { message: string } | null;
  /** The user dropped a box at a place in the drawing. */
  onMove: (id: string, x: number, y: number) => void;
  onMerge: (ids: string[]) => void;
  onSplit: (id: string) => void;
  onResetLayout: () => void;
}

type BoxData = {
  component: Component;
  dimmed: boolean;
  selected: boolean;
  picked: boolean;
  /** For a library the selected box uses: its place in the order they lift up. */
  lifted: number | null;
};

/** The box under the pointer, and where the pointer is in the canvas. */
interface Hover {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
}
type BoxNode = Node<BoxData, 'box' | 'program'>;

const nodeTypes = { box: ComponentBox, program: ProgramChip };


/**
 * The Render stage: lay out the simplified diagram and draw it. Click a box
 * to see what it contains and how it connects.
 */
export function RenderPanel({
  diagram: simplified,
  positions,
  onRendered,
  editing,
  busy,
  error: editError,
  onMove,
  onMerge,
  onSplit,
  onResetLayout,
}: Props) {
  // What is drawn: the simplified diagram without a frontend's shell.
  const diagram = useMemo(() => simplified && drawnDiagram(simplified), [simplified]);
  const [boxes, setBoxes] = useState<Map<string, PlacedBox> | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [hover, setHover] = useState<Hover | null>(null);
  // The component opened over the diagram to show its files.
  const [opened, setOpened] = useState<string | null>(null);
  // Boxes Shift-clicked to merge.
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  // Read when the diagram is laid out, not a reason to lay it out again:
  // a move already shows where the box was dropped.
  const placed = useRef(positions);
  placed.current = positions;
  const canvas = useRef<HTMLDivElement>(null);
  // Through a ref, so a new callback from the parent doesn't redo the layout.
  const rendered = useRef(onRendered);
  rendered.current = onRendered;

  useEffect(() => {
    if (!diagram) return;
    let current = true;
    setBoxes(null);
    setSelected(null);
    setHover(null);
    setOpened(null);
    setPicked(new Set());
    layoutDiagram(diagram, placed.current).then(
      (placed) => {
        if (!current) return;
        setBoxes(placed);
        setError(null);
        rendered.current();
      },
      (err) => { if (current) setError(errorMessage(err)); },
    );
    return () => { current = false; };
  }, [diagram]);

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

  // The outside libraries the selected box uses, left to right: they lift
  // up out of the libraries row, one after another.
  const lifted = useMemo(() => {
    const order = new Map<string, number>();
    if (!selected || !boxes) return order;
    const used = links
      .filter((l) => l.from === selected && isExternal(byId.get(l.to) ?? { kind: Kind.KindModule }))
      .map((l) => l.to)
      .sort((a, b) => (boxes.get(a)?.x ?? 0) - (boxes.get(b)?.x ?? 0));
    used.forEach((id, i) => order.set(id, i));
    return order;
  }, [selected, links, byId, boxes]);

  const nodes: BoxNode[] = useMemo(() => {
    if (!boxes) return [];
    return components.flatMap((c) => {
      const b = boxes.get(c.id);
      if (!b) return [];
      return [{
        id: c.id,
        type: inProgramsLane(c) ? 'program' as const : 'box' as const,
        position: { x: b.x, y: b.y },
        width: b.width,
        height: b.height,
        data: {
          component: c,
          dimmed: related !== null && !related.has(c.id),
          selected: c.id === selected,
          picked: picked.has(c.id),
          lifted: lifted.get(c.id) ?? null,
        },
        // Above the lines and the boxes beside it while lifted.
        zIndex: lifted.has(c.id) ? 10 : 0,
        draggable: true,
        connectable: false,
      }];
    });
  }, [boxes, components, related, selected, picked, lifted]);

  // Moves a box while it is dragged; the drop is saved by onNodeDragStop.
  const onNodesChange: OnNodesChange<BoxNode> = (changes) => {
    const moves = changes.getByType('position');
    if (moves.length === 0) return;
    setBoxes((held) => {
      if (!held) return held;
      const next = new Map(held);
      for (const { id, position } of moves) {
        const b = next.get(id);
        if (b && position) next.set(id, { ...b, x: position.x, y: position.y });
      }
      return next;
    });
  };

  const togglePick = (id: string) => {
    setPicked((held) => {
      const next = new Set(held);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  };

  // Links to outside libraries are not drawn: the libraries the selected
  // box uses lift up instead.
  const drawnLinks = useMemo(() => links.filter((l) => {
    const to = byId.get(l.to);
    return to === undefined || !isExternal(to);
  }), [links, byId]);

  const edges: Edge[] = useMemo(() => {
    const maxImports = Math.max(1, ...drawnLinks.map((l) => l.imports));
    return drawnLinks.map((l, i) => {
      const from = byId.get(l.from);
      const to = byId.get(l.to);
      const external = to !== undefined && isExternal(to);
      const style = linkStyle(l.kind, from);
      const active = selected !== null && (l.from === selected || l.to === selected);
      const dimmed = selected !== null && !active;
      const color = active ? 'var(--accent)' : external ? EXTERNAL_COLOR : LINK_COLORS[style];
      // A program in the lane above links down into the top of a box.
      const fromLane = from !== undefined && inProgramsLane(from);
      const toLane = to !== undefined && inProgramsLane(to);
      // Outside libraries sit in a row below: their links come down into
      // their top.
      // A link back to a column on its left, such as a page using a helper
      // from the shell, is drawn faint so the columns still read left to
      // right.
      const fromBox = boxes?.get(l.from);
      const toBox = boxes?.get(l.to);
      const backward = !fromLane && !toLane && !external && fromBox !== undefined && toBox !== undefined && toBox.x < fromBox.x;
      return {
        id: `e${i}`,
        source: l.from,
        target: l.to,
        sourceHandle: fromLane ? 'down' : external ? 'below' : 'out',
        targetHandle: toLane ? 'up' : fromLane || external ? 'top' : 'in',
        // Thicker for links made of more import statements.
        style: {
          stroke: color,
          strokeWidth: style === 'start' ? 1.25 : 1 + 2 * Math.sqrt(l.imports / maxImports),
          strokeDasharray: external ? '4 3' : style === 'start' ? '2 3' : undefined,
          opacity: dimmed ? 0.12 : active ? 1 : backward ? 0.25 : style === 'start' ? 0.7 : 1,
        },
        markerEnd: { type: MarkerType.ArrowClosed, color, width: 16, height: 16 },
        zIndex: active ? 1 : 0,
      };
    });
  }, [drawnLinks, byId, selected, boxes]);

  if (!diagram) {
    return <p className="page-text">Simplify the repository first, then its architecture diagram is drawn here.</p>;
  }
  if (components.length === 0) {
    return <p className="page-text">There is nothing to draw: the diagram has no components.</p>;
  }

  const chosen = selected ? byId.get(selected) : undefined;
  const hovered = hover ? byId.get(hover.id) : undefined;
  const openedComponent = opened ? byId.get(opened) : undefined;

  // The hover card is drawn over the canvas, not inside it, so it stays the
  // same size at any zoom.
  const track = (event: MouseEvent, id: string) => {
    const r = canvas.current?.getBoundingClientRect();
    if (r) setHover({ id, x: event.clientX - r.left, y: event.clientY - r.top, width: r.width, height: r.height });
  };

  return (
    <div className="render-panel">
      {error && <p className="import-error" role="alert">Could not lay out the diagram: {error}</p>}
      {editError && <p className="import-error" role="alert">{editError.message}</p>}
      {/* Above the canvas, not on it, so it never covers a box. */}
      <ul className="render-legend" aria-label="Legend">
        {KINDS.map(({ kind, label }) => (
          <li key={kind}><span className={`kind-dot kind-${kind}`} aria-hidden="true" />{label}</li>
        ))}
        {LINKS.filter(({ kind }) => links.some((l) => linkStyle(l.kind, byId.get(l.from)) === kind)).map(({ kind, label, hint }) => (
          <li key={kind} title={hint}><span className={`link-swatch link-${kind}`} aria-hidden="true" />{label}</li>
        ))}
        {components.some((c) => c.id in positions) && (
          <li className="legend-action">
            <button type="button" className="btn-link" disabled={busy || editing} onClick={onResetLayout}>
              Reset layout
            </button>
          </li>
        )}
      </ul>
      <div className="render-canvas" ref={canvas}>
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
            onNodesChange={onNodesChange}
            onNodeDragStop={(_, n) => {
              onMove(n.id, n.position.x, n.position.y);
            }}
            // Shift-click picks boxes to merge; React Flow's own selection
            // is not used.
            selectionKeyCode={null}
            multiSelectionKeyCode={null}
            onNodeClick={(e, n) => {
              if (e.shiftKey) {
                togglePick(n.id);
                return;
              }
              if (canOpen(byId.get(n.id))) {
                setOpened(n.id);
                setHover(null);
                return;
              }
              setSelected((s) => (s === n.id ? null : n.id));
            }}
            onPaneClick={() => setSelected(null)}
            onNodeMouseEnter={(e, n) => track(e, n.id)}
            onNodeMouseMove={(e, n) => track(e, n.id)}
            onNodeMouseLeave={() => setHover(null)}
            onNodeDragStart={() => setHover(null)}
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
        {picked.size > 0 && (
          <div className="merge-bar" role="toolbar" aria-label="Merge boxes">
            <span>
              {[...picked].map((id) => byId.get(id)?.name ?? id).join(', ')}
              {picked.size < 2 && ' · Shift-click another box to merge with'}
            </span>
            <button
              type="button"
              className="btn-primary"
              disabled={picked.size < 2 || busy || editing}
              onClick={() => onMerge([...picked])}
            >
              Merge {picked.size > 1 ? picked.size : ''} boxes
            </button>
            <button type="button" className="btn-secondary" onClick={() => setPicked(new Set())}>Cancel</button>
          </div>
        )}
        {chosen && (
          <Details
            c={chosen}
            diagram={diagram}
            byId={byId}
            canSplit={!busy && !editing}
            onSplit={() => onSplit(chosen.id)}
            onClose={() => setSelected(null)}
          />
        )}
        {hover && hovered && hovered.id !== selected && !opened && <HoverCard c={hovered} at={hover} />}
        {openedComponent && (
          <ComponentInside component={openedComponent} components={components} onClose={() => setOpened(null)} />
        )}
      </div>
      <p className="extract-note">
        {components.some(inProgramsLane) && 'Programs sit in the lane on top, over the code they start. '}
        {components.some(isExternal) && 'Outside libraries sit along the bottom; click a box and the ones it uses lift up. '}
        Point at a box to see what it does; click it to see its packages and links, or to open a frontend box (⤢) into its files.
        Drag a box to move it: it stays there. Shift-click two or more boxes to merge them into one.
      </p>
    </div>
  );
}

function ComponentBox({ data }: NodeProps<BoxNode>) {
  const { component: c, dimmed, selected, picked, lifted } = data;
  const mark = entryMark(c);
  return (
    <div
      className={`arch-box box-${c.kind}${dimmed ? ' is-dimmed' : ''}${selected ? ' is-selected' : ''}${picked ? ' is-picked' : ''}${lifted !== null ? ' is-lifted' : ''}`}
      // Each library lifts a moment after the one on its left.
      style={{ height: BOX_HEIGHT, '--lift-delay': `${(lifted ?? 0) * 70}ms` } as CSSProperties}
    >
      <Handle id="in" type="target" position={Position.Left} className="arch-handle" isConnectable={false} />
      <Handle id="top" type="target" position={Position.Top} className="arch-handle" isConnectable={false} />
      <span className="arch-name">{c.name}</span>
      <span className="arch-meta">
        {boxMeta(c)}
        {mark && <span className="entry-mark">{mark.label}</span>}
      </span>
      <Handle id="out" type="source" position={Position.Right} className="arch-handle" isConnectable={false} />
      <Handle id="below" type="source" position={Position.Bottom} className="arch-handle" isConnectable={false} />
    </div>
  );
}

/** A program in the lane above the diagram: where something starts. */
function ProgramChip({ data }: NodeProps<BoxNode>) {
  const { component: c, dimmed, selected, picked } = data;
  const mark = entryMark(c);
  return (
    <div
      className={`program-chip${c.tool ? ' is-tool' : ''}${dimmed ? ' is-dimmed' : ''}${selected ? ' is-selected' : ''}${picked ? ' is-picked' : ''}`}
      style={{ height: PROGRAM_HEIGHT }}
    >
      <span className="program-play" aria-hidden="true">▶</span>
      <span className="arch-name">{c.name}</span>
      {mark && <span className="entry-mark">{mark.label}</span>}
      <Handle id="down" type="source" position={Position.Bottom} className="arch-handle" isConnectable={false} />
      <Handle id="up" type="target" position={Position.Bottom} className="arch-handle" isConnectable={false} />
    </div>
  );
}

interface DetailsProps {
  c: Component;
  diagram: Diagram;
  byId: Map<string, Component>;
  /** Whether Split can be pressed now. */
  canSplit: boolean;
  onSplit: () => void;
  onClose: () => void;
}

function Details({ c, diagram, byId, canSplit, onSplit, onClose }: DetailsProps) {
  const { links } = diagram;
  const name = (id: string) => byId.get(id)?.name ?? id;
  const names = (keep: (l: Diagram['links'][number]) => boolean, end: 'from' | 'to') =>
    links.filter(keep).map((l) => name(l[end])).sort();
  const isCall = (l: Diagram['links'][number]) => l.kind === EdgeKind.EdgeCall;
  const uses = names((l) => l.from === c.id && !isCall(l), 'to');
  const calls = names((l) => l.from === c.id && isCall(l), 'to');
  const usedBy = names((l) => l.to === c.id && !isCall(l), 'from');
  const calledBy = names((l) => l.to === c.id && isCall(l), 'from');
  const { packages } = c;
  const mark = entryMark(c);

  return (
    <aside className="render-details" aria-label={`${c.name} details`}>
      <div className="details-head">
        <span className={`kind-dot kind-${c.kind}`} aria-hidden="true" />
        <h3 className="details-name">{c.name}</h3>
        <button type="button" className="details-close" aria-label="Close details" onClick={onClose}>×</button>
      </div>
      <p className="details-kind">
        {mark && <span className="entry-mark" title={mark.meaning}>{mark.label}</span>}
        {kindLabel(c.kind)}
        {!isExternal(c) && ` · ${count(c.files, 'file')}`}
        {c.languages.length > 0 && ` · ${c.languages.map(languageName).join(', ')}`}
      </p>
      <p className="details-doc">{describe(c)}</p>
      {c.members.length > 0 && (
        <div className="details-section">
          <DetailList title="Merged from" items={c.members} />
          <button type="button" className="btn-secondary details-split" disabled={!canSplit} onClick={onSplit}>
            Split into {c.members.length} boxes
          </button>
        </div>
      )}
      <DetailList title="Packages" items={packages} />
      <DetailList title={c.main ? 'Starts' : 'Uses'} items={uses} />
      <DetailList title="Calls" items={calls} />
      <DetailList title="Used by" items={usedBy} />
      <DetailList title="Called by" items={calledBy} />
      {links.length > 0 && uses.length + calls.length + usedBy.length + calledBy.length === 0 && (
        <p className="details-empty">Not linked to any other box at this detail level.</p>
      )}
    </aside>
  );
}

/** Whether a box can be opened to show its files: frontend code can. */
function canOpen(c: Component | undefined): boolean {
  return c !== undefined && isFrontend(c);
}

/** A card by the pointer saying what the box under it is and does. */
function HoverCard({ c, at }: { c: Component; at: Hover }) {
  const mark = entryMark(c);
  // Open toward the side with room, so the card stays inside the canvas.
  const left = at.x > at.width - 300;
  const up = at.y > at.height - 160;
  return (
    <div
      className="hover-card"
      role="tooltip"
      style={{
        left: at.x + (left ? -14 : 14),
        top: at.y + (up ? -14 : 18),
        transform: `translate(${left ? '-100%' : '0'}, ${up ? '-100%' : '0'})`,
      }}
    >
      <div className="hover-head">
        <span className={`kind-dot kind-${c.kind}`} aria-hidden="true" />
        <span className="hover-name">{c.name}</span>
        {mark && <span className="entry-mark">{mark.label}</span>}
      </div>
      <p className="hover-kind">{mark ? mark.meaning : kindLabel(c.kind)}</p>
      <p className="hover-doc">{describe(c)}</p>
      {!isExternal(c) && (
        <p className="hover-meta">
          {count(c.files, 'file')} · {count(c.packages.length, 'package')} · {canOpen(c) ? 'click to open its files' : 'click for details'}
        </p>
      )}
    </div>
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
