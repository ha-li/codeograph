import { Kind } from '../../bindings/github.com/ha-li/codeograph/internal/simplify';
import { count, entryMark, isExternal, isFrontend } from '../labels';
import type { Component, Diagram, Positions } from '../pipeline';

/** A component box placed by the layout. */
export interface PlacedBox {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export const BOX_HEIGHT = 52;
/** Height of a program chip in the lane above the diagram. */
export const PROGRAM_HEIGHT = 36;
/** Space between the diagram and the programs row above it or the
 * libraries row below it. */
const LANE_GAP = 56;
/** Space between two boxes in the programs or libraries row. */
const ROW_GAP = 16;
/** A program chip's padding and play icon (.program-chip). */
const PROGRAM_PADDING = 40;
const MIN_WIDTH = 110;
const MAX_WIDTH = 260;
/** Horizontal padding inside a box, plus its coloured left border. */
const BOX_PADDING = 32;
export const NAME_FONT = '600 13px -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif';
export const META_FONT = '11px -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif';
const MARK_FONT = '600 10px ui-monospace, SFMono-Regular, Menlo, monospace';
/** The badge's padding and its gap from the text before it (.entry-mark). */
const MARK_PADDING = 16;

/**
 * The second line of a box: its size, or "library" for external ones, and
 * ⤢ when it opens to show its files.
 */
export function boxMeta(c: Pick<Component, 'kind' | 'files' | 'sources'>): string {
  if (isExternal(c)) return 'library';
  return count(c.files, 'file') + (isFrontend(c) ? ' · ⤢' : '');
}

/**
 * Whether a link between two boxes decides their columns. Links between
 * frontend boxes do not, except from where the frontend starts: the shell
 * starts every page, but pages also import each other and helpers back
 * from the shell, and following those would scatter the pages over several
 * columns. The links are still drawn.
 */
function placesColumns(from: Component, to: Component): boolean {
  return from.kind === Kind.KindEntry || !(isFrontend(from) && isFrontend(to));
}

/**
 * What is drawn of a simplified diagram. A frontend's shell, the entry box
 * that starts its pages, is left out with its links, and so are libraries
 * only it used: the pages say what the frontend does, and the shell only
 * joins them. A frontend that is a single box is drawn, or it would vanish.
 */
export function drawnDiagram(diagram: Diagram): Diagram {
  const byId = new Map(diagram.components.map((c) => [c.id, c]));
  const shells = new Set(
    diagram.components
      .filter((c) => c.kind === Kind.KindEntry && isFrontend(c))
      .filter((c) => diagram.links.some((l) => {
        const to = byId.get(l.to);
        return l.from === c.id && to !== undefined && isFrontend(to);
      }))
      .map((c) => c.id),
  );
  if (shells.size === 0) return diagram;
  const links = diagram.links.filter((l) => !shells.has(l.from) && !shells.has(l.to));
  const usedLibraries = new Set(links.map((l) => l.to));
  return {
    ...diagram,
    components: diagram.components.filter((c) => !shells.has(c.id) && (!isExternal(c) || usedLibraries.has(c.id))),
    links,
  };
}

/** Whether a component is drawn in the programs lane rather than the diagram. */
export function inProgramsLane(c: Pick<Component, 'main'>): boolean {
  return c.main;
}

/**
 * Places the diagram's components left to right, in columns that follow
 * the links: whatever uses a component sits to its left. Boxes are wider
 * than they are tall, so a component that uses many others fans out into a
 * column rather than a long row. Widths fit the labels, up to a limit
 * beyond which names are cut short.
 *
 * Columns line up: every box in a column starts at the same left edge,
 * and entry points have the first column to themselves.
 *
 * Programs (Go main packages) and outside libraries are not columns of the
 * diagram: programs sit in a row above it, each over the code it starts,
 * and libraries in a row below it, each under the code that uses it.
 */
export async function layoutDiagram(diagram: Diagram, positions: Positions): Promise<Map<string, PlacedBox>> {
  const measure = textMeasurer();
  const programs = diagram.components.filter(inProgramsLane);
  const libraries = diagram.components.filter((c) => !inProgramsLane(c) && isExternal(c));
  const components = diagram.components.filter((c) => !inProgramsLane(c) && !isExternal(c));
  const byId = new Map(components.map((c) => [c.id, c]));
  const links = diagram.links.filter((l) => {
    const from = byId.get(l.from);
    const to = byId.get(l.to);
    return from !== undefined && to !== undefined && placesColumns(from, to);
  });

  const boxes = await layoutColumns(
    components.map((c) => ({
      id: c.id,
      width: clamp(
        Math.max(measure(c.name, NAME_FONT), metaWidth(c, measure)) + BOX_PADDING,
        MIN_WIDTH,
        MAX_WIDTH,
      ),
      height: BOX_HEIGHT,
      column: c.kind === Kind.KindEntry ? 'first' : undefined,
    })),
    links,
  );
  // Libraries first, so a program that uses one can sit over it.
  placeLibraries(libraries, diagram.links, boxes, measure);
  placePrograms(programs, diagram.links, boxes, measure);
  // Boxes the user moved stay where they put them.
  for (const [id, p] of Object.entries(positions)) {
    const b = boxes.get(id);
    if (b) boxes.set(id, { ...b, x: p.x, y: p.y });
  }
  return boxes;
}

/** A box to place in a row, and the boxes it links to. */
interface RowBox {
  id: string;
  width: number;
  height: number;
  /** The boxes it links to: it sits over or under their middle. */
  anchors: PlacedBox[];
  /** Boxes with a lower rank come first in the row. */
  rank: number;
  name: string;
}

/** Where a row may run before it wraps onto a new line below. */
interface RowBounds {
  left: number;
  right: number;
}

/**
 * Adds a row of boxes at height y to boxes. Each sits over or under the
 * middle of the boxes it links to, as near as the boxes beside it allow,
 * ordered by rank and then by that place. With bounds, the row is broken
 * into lines that each fit between them, one under the other.
 */
function placeRow(row: RowBox[], y: number, boxes: Map<string, PlacedBox>, bounds?: RowBounds): void {
  const wanted = row.map((r) => {
    const centre = r.anchors.length > 0
      ? r.anchors.reduce((sum, b) => sum + b.x + b.width / 2, 0) / r.anchors.length
      : r.width / 2;
    return { r, x: centre - r.width / 2 };
  });
  wanted.sort((a, b) => a.r.rank - b.r.rank || a.x - b.x || a.r.name.localeCompare(b.r.name));

  // As few lines as fit the bounds, with the boxes shared evenly between
  // them, in order: no line is left with a single box.
  const total = wanted.reduce((sum, w) => sum + w.r.width + ROW_GAP, -ROW_GAP);
  const count = bounds ? Math.max(1, Math.ceil(total / (bounds.right - bounds.left))) : 1;
  const share = total / count;
  const lines: (typeof wanted)[] = [[]];
  let used = 0;
  for (const w of wanted) {
    const line = lines[lines.length - 1];
    const needed = used + (line.length > 0 ? ROW_GAP : 0) + w.r.width;
    if (line.length > 0 && lines.length < count && needed > share + w.r.width / 2) {
      lines.push([w]);
      used = w.r.width;
    } else {
      line.push(w);
      used = needed;
    }
  }

  let top = y;
  for (const line of lines) {
    // Left to right, each box at its place or just after the one before.
    const xs: number[] = [];
    let right = -Infinity;
    for (const { r, x } of line) {
      xs.push(Math.max(x, right + ROW_GAP, bounds?.left ?? -Infinity));
      right = xs[xs.length - 1] + r.width;
    }
    // Then right to left, so the line ends inside the bounds.
    if (bounds) {
      let limit = bounds.right;
      for (let i = line.length - 1; i >= 0; i--) {
        xs[i] = Math.min(xs[i], limit - line[i].r.width);
        limit = xs[i] - ROW_GAP;
      }
    }
    line.forEach(({ r }, i) => boxes.set(r.id, { id: r.id, x: xs[i], y: top, width: r.width, height: r.height }));
    top += Math.max(...line.map(({ r }) => r.height)) + ROW_GAP;
  }
}

/** How wide the libraries row may be at least, however narrow the diagram. */
const MIN_ROW_WIDTH = 960;
/** How much wider than the diagram the libraries row may be before it wraps. */
const ROW_STRETCH = 1.5;

/**
 * Adds the outside libraries to boxes, in a row under the diagram, each
 * under the boxes that use it.
 */
function placeLibraries(
  libraries: Component[],
  links: Diagram['links'],
  boxes: Map<string, PlacedBox>,
  measure: (text: string, font: string) => number,
): void {
  if (libraries.length === 0) return;
  const placed = [...boxes.values()];
  const bottom = placed.length > 0 ? Math.max(...placed.map((b) => b.y + b.height)) : 0;
  // Wrap rather than run far past the diagram, which would shrink it all
  // to fit the canvas.
  const left = placed.length > 0 ? Math.min(...placed.map((b) => b.x)) : 0;
  const right = placed.length > 0 ? Math.max(...placed.map((b) => b.x + b.width)) : 0;
  const bounds = { left, right: left + Math.max((right - left) * ROW_STRETCH, MIN_ROW_WIDTH) };
  placeRow(libraries.map((c) => ({
    id: c.id,
    name: c.name,
    width: clamp(Math.max(measure(c.name, NAME_FONT), metaWidth(c, measure)) + BOX_PADDING, MIN_WIDTH, MAX_WIDTH),
    height: BOX_HEIGHT,
    anchors: links.filter((l) => l.to === c.id).flatMap((l) => boxes.get(l.from) ?? []),
    rank: 0,
  })), bottom + LANE_GAP, boxes, bounds);
}

/**
 * Adds the programs to boxes, in a row above the diagram, each over what
 * it starts. The app's own programs come first and tools after them, so a
 * tool never takes the place over the code the app starts.
 */
function placePrograms(
  programs: Component[],
  links: Diagram['links'],
  boxes: Map<string, PlacedBox>,
  measure: (text: string, font: string) => number,
): void {
  if (programs.length === 0) return;
  const placed = [...boxes.values()];
  const top = placed.length > 0 ? Math.min(...placed.map((b) => b.y)) : 0;
  placeRow(programs.map((c) => ({
    id: c.id,
    name: c.name,
    width: clamp(measure(c.name, NAME_FONT) + markWidth(c, measure) + PROGRAM_PADDING, MIN_WIDTH, MAX_WIDTH),
    height: PROGRAM_HEIGHT,
    anchors: links.filter((l) => l.from === c.id).flatMap((l) => boxes.get(l.to) ?? []),
    rank: c.tool ? 1 : 0,
  })), top - LANE_GAP - PROGRAM_HEIGHT, boxes);
}

/** The width of a component's badge and the space before it, or 0. */
function markWidth(c: Component, measure: (text: string, font: string) => number): number {
  const mark = entryMark(c);
  return mark ? measure(mark.label, MARK_FONT) + MARK_PADDING : 0;
}

/** The width of a box's second line: its size, and its entry badge if any. */
function metaWidth(c: Component, measure: (text: string, font: string) => number): number {
  return measure(boxMeta(c), META_FONT) + markWidth(c, measure);
}

/** A box to place in columns, with its size measured. */
export interface ColumnBox {
  id: string;
  width: number;
  height: number;
  /** A column the box has to itself with others like it, if any. */
  column?: 'first' | 'last';
}

/**
 * Places boxes left to right in columns that follow the links: whatever
 * uses a box sits to its left. Every box in a column starts at the same
 * left edge. It is the one layout used for every diagram the app draws.
 */
export async function layoutColumns(
  boxes: ColumnBox[],
  links: { from: string; to: string }[],
): Promise<Map<string, PlacedBox>> {
  const graph = {
    id: 'root',
    layoutOptions: {
      'elk.algorithm': 'layered',
      'elk.direction': 'RIGHT',
      'elk.spacing.nodeNode': '18',
      'elk.layered.spacing.nodeNodeBetweenLayers': '80',
      // A box's column is the longest chain of links from a box nothing
      // links to, so boxes at the same depth line up. ELK's default keeps
      // links short instead, which lets a box drift toward what it uses.
      'elk.layered.layering.strategy': 'LONGEST_PATH_SOURCE',
      'elk.layered.crossingMinimization.strategy': 'LAYER_SWEEP',
      'elk.layered.nodePlacement.strategy': 'NETWORK_SIMPLEX',
      // Cycles are possible; ELK reverses some links internally to break
      // them, which only affects the order of layers.
      'elk.layered.cycleBreaking.strategy': 'GREEDY',
      // Lay out unconnected parts (such as a Go backend and its frontend)
      // as one graph, so they share the first and last columns instead of
      // each getting their own.
      'elk.separateConnectedComponents': 'false',
    },
    children: boxes.map((b) => ({ id: b.id, width: b.width, height: b.height, layoutOptions: columnOptions(b.column) })),
    edges: links.map((l, i) => ({ id: `e${i}`, sources: [l.from], targets: [l.to] })),
  };

  // Loaded on first use: the layout engine is most of the app's code.
  const { default: ELK } = await import('elkjs/lib/elk.bundled.js');
  const placed = await new ELK().layout(graph);
  const out = new Map<string, PlacedBox>();
  for (const n of placed.children ?? []) {
    out.set(n.id, { id: n.id, x: n.x ?? 0, y: n.y ?? 0, width: n.width ?? MIN_WIDTH, height: n.height ?? BOX_HEIGHT });
  }
  return out;
}

/** ELK options for one box: where it sits in its column, and which column. */
function columnOptions(column: ColumnBox['column']): Record<string, string> {
  // ELK centres each box in its column unless told otherwise, which leaves
  // narrow boxes out of line with wide ones.
  const options: Record<string, string> = { 'elk.alignment': 'LEFT' };
  // SEPARATE: the column holds only these boxes, so an internal package at
  // the end of a chain does not land among the external libraries.
  if (column === 'first') options['elk.layered.layering.layerConstraint'] = 'FIRST_SEPARATE';
  if (column === 'last') options['elk.layered.layering.layerConstraint'] = 'LAST_SEPARATE';
  return options;
}

/** Returns a function that measures text width in pixels for a CSS font. */
export function textMeasurer(): (text: string, font: string) => number {
  const ctx = document.createElement('canvas').getContext('2d');
  return (text, font) => {
    if (!ctx) return text.length * 7.5;
    ctx.font = font;
    return Math.ceil(ctx.measureText(text).width);
  };
}

export function clamp(n: number, lo: number, hi: number): number {
  return Math.min(hi, Math.max(lo, n));
}
