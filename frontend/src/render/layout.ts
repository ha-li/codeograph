import type { Diagram } from '../../bindings/github.com/ha-li/codeograph/internal/simplify/tile';

/** A component box placed by the layout. */
export interface PlacedBox {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export const BOX_HEIGHT = 52;
const MIN_WIDTH = 110;
const MAX_WIDTH = 260;
/** Horizontal padding inside a box, plus its coloured left border. */
const BOX_PADDING = 32;
const NAME_FONT = '600 13px -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif';
const META_FONT = '11px -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif';

/** The second line of a box: its size, or "library" for external ones. */
export function boxMeta(kind: string, files: number): string {
  if (kind === 'external') return 'library';
  return `${files} ${files === 1 ? 'file' : 'files'}`;
}

/**
 * Places the diagram's components left to right, in layers that follow the
 * links: whatever uses a component sits to its left. Boxes are wider than
 * they are tall, so a component that uses many others fans out into a
 * column rather than a long row. Widths fit the labels,
 * up to a limit beyond which names are cut short.
 */
export async function layoutDiagram(diagram: Diagram): Promise<Map<string, PlacedBox>> {
  const components = diagram.components ?? [];
  const links = diagram.links ?? [];
  const measure = textMeasurer();

  const graph = {
    id: 'root',
    layoutOptions: {
      'elk.algorithm': 'layered',
      'elk.direction': 'RIGHT',
      'elk.spacing.nodeNode': '18',
      'elk.layered.spacing.nodeNodeBetweenLayers': '80',
      'elk.layered.crossingMinimization.strategy': 'LAYER_SWEEP',
      'elk.layered.nodePlacement.strategy': 'NETWORK_SIMPLEX',
      // Cycles are possible; ELK reverses some links internally to break
      // them, which only affects the order of layers.
      'elk.layered.cycleBreaking.strategy': 'GREEDY',
    },
    children: components.map((c) => ({
      id: c.id,
      width: clamp(
        Math.max(measure(c.name, NAME_FONT), measure(boxMeta(c.kind, c.files), META_FONT)) + BOX_PADDING,
        MIN_WIDTH,
        MAX_WIDTH,
      ),
      height: BOX_HEIGHT,
    })),
    edges: links.map((l, i) => ({ id: `e${i}`, sources: [l.from], targets: [l.to] })),
  };

  // Loaded on first use: the layout engine is most of the app's code.
  const { default: ELK } = await import('elkjs/lib/elk.bundled.js');
  const placed = await new ELK().layout(graph);
  const boxes = new Map<string, PlacedBox>();
  for (const n of placed.children ?? []) {
    boxes.set(n.id, { id: n.id, x: n.x ?? 0, y: n.y ?? 0, width: n.width ?? MIN_WIDTH, height: n.height ?? BOX_HEIGHT });
  }
  return boxes;
}

/** Returns a function that measures text width in pixels for a CSS font. */
function textMeasurer(): (text: string, font: string) => number {
  const ctx = document.createElement('canvas').getContext('2d');
  return (text, font) => {
    if (!ctx) return text.length * 7.5;
    ctx.font = font;
    return Math.ceil(ctx.measureText(text).width);
  };
}

function clamp(n: number, lo: number, hi: number): number {
  return Math.min(hi, Math.max(lo, n));
}
