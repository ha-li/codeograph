import { useEffect, useMemo, useState } from 'react';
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
import type { Component } from '../pipeline';
import { count, errorMessage } from '../labels';
import { EXTERNAL_COLOR, LINK_COLORS } from '../render/colors';
import { fileMeta, insideOf, layoutInside, outerMeta, type FileBox, type OuterBox } from '../render/expansion';
import { BOX_HEIGHT, type PlacedBox } from '../render/layout';
import { Kind } from '../../bindings/github.com/ha-li/codeograph/internal/simplify';

interface Props {
  /** The component to look inside; it has source files. */
  component: Component;
  /** Every component of the diagram, to find what it links to. */
  components: Component[];
  onClose: () => void;
}

type InsideNode =
  | Node<{ file: FileBox }, 'file'>
  | Node<{ outer: OuterBox }, 'outer'>;

const nodeTypes = { file: FileNode, outer: OuterNode };

/**
 * A component opened up over the diagram: its files, the imports between
 * them, what uses it (left) and what it uses and calls (right).
 */
export function ComponentInside({ component, components, onClose }: Props) {
  const inside = useMemo(() => insideOf(component, components), [component, components]);
  const [boxes, setBoxes] = useState<Map<string, PlacedBox> | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let current = true;
    setBoxes(null);
    layoutInside(inside).then(
      (placed) => { if (current) setBoxes(placed); },
      (err) => { if (current) setError(errorMessage(err)); },
    );
    return () => { current = false; };
  }, [inside]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose(); };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const nodes: InsideNode[] = useMemo(() => {
    if (!boxes) return [];
    const at = (id: string) => {
      const b = boxes.get(id);
      return b ? { position: { x: b.x, y: b.y }, width: b.width, height: b.height } : null;
    };
    return [
      ...inside.files.flatMap((file) => {
        const p = at(file.id);
        return p ? [{ id: file.id, type: 'file' as const, ...p, data: { file }, connectable: false }] : [];
      }),
      ...inside.outer.flatMap((outer) => {
        const p = at(outer.id);
        return p ? [{ id: outer.id, type: 'outer' as const, ...p, data: { outer }, connectable: false }] : [];
      }),
    ];
  }, [boxes, inside]);

  const edges: Edge[] = useMemo(() => inside.links.map((l, i) => {
    const to = inside.outer.find((o) => o.id === l.to);
    const color = to?.component.kind === Kind.KindExternal ? EXTERNAL_COLOR : LINK_COLORS[l.kind];
    return {
      id: `i${i}`,
      source: l.from,
      target: l.to,
      style: { stroke: color, strokeWidth: l.kind === 'call' ? 2 : 1.25 },
      markerEnd: { type: MarkerType.ArrowClosed, color, width: 14, height: 14 },
    };
  }), [inside]);

  const react = inside.files.filter((f) => f.react).length;

  return (
    <div className="inside-backdrop" onClick={onClose}>
      <section
        className="inside-panel"
        role="dialog"
        aria-label={`Inside ${component.name}`}
        onClick={(e) => e.stopPropagation()}
      >
        <header className="details-head">
          <span className={`kind-dot kind-${component.kind}`} aria-hidden="true" />
          <h3 className="details-name">{component.name}</h3>
          <span className="inside-meta">
            {count(inside.files.length, 'file')} · {count(react, 'React component')}
          </span>
          <button type="button" className="details-close" aria-label="Close" onClick={onClose}>×</button>
        </header>
        <div className="inside-canvas">
          {error && <p className="import-error" role="alert">Could not lay out the files: {error}</p>}
          {boxes && (
            <ReactFlow
              nodes={nodes}
              edges={edges}
              nodeTypes={nodeTypes}
              forceColorMode="light"
              fitView
              fitViewOptions={{ padding: 0.12 }}
              minZoom={0.1}
              maxZoom={2}
              nodesConnectable={false}
              edgesFocusable={false}
            >
              <Background gap={20} size={1} color="rgba(20, 44, 52, 0.1)" />
              <Controls showInteractive={false} />
            </ReactFlow>
          )}
        </div>
        <p className="extract-note">
          Left: what uses these files. Right: what they use, with purple lines for calls to the Go backend. Press Esc or click outside to close.
        </p>
      </section>
    </div>
  );
}

function FileNode({ data }: NodeProps<Node<{ file: FileBox }, 'file'>>) {
  const { file } = data;
  return (
    <div className={`arch-box file-box${file.react ? ' is-react' : ''}`} style={{ height: BOX_HEIGHT }} title={file.path}>
      <Handle type="target" position={Position.Left} className="arch-handle" isConnectable={false} />
      <span className="arch-name">{file.label}</span>
      <span className="arch-meta">{fileMeta(file)}</span>
      <Handle type="source" position={Position.Right} className="arch-handle" isConnectable={false} />
    </div>
  );
}

function OuterNode({ data }: NodeProps<Node<{ outer: OuterBox }, 'outer'>>) {
  const { outer } = data;
  return (
    <div className={`arch-box box-${outer.component.kind} outer-box`} style={{ height: BOX_HEIGHT }}>
      <Handle type="target" position={Position.Left} className="arch-handle" isConnectable={false} />
      <span className="arch-name">{outer.component.name}</span>
      <span className="arch-meta">{outerMeta(outer)}</span>
      <Handle type="source" position={Position.Right} className="arch-handle" isConnectable={false} />
    </div>
  );
}
