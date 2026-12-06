import { useCallback, useEffect, useState } from 'react';
import type React from 'react';

interface Options {
  /** Width used on first launch and after a double-click reset. */
  initial: number;
  min: number;
  max: number;
  /** Always leave at least this much room for the rest of the window. */
  reserve: number;
  /** localStorage key, so the width survives restarts. */
  storageKey: string;
}

const KEY_STEP = 16;

/**
 * Width state for a panel resized by dragging a separator. Returns the width
 * plus the props to spread onto the separator element.
 */
export function useResizableWidth({ initial, min, max, reserve, storageKey }: Options) {
  const clamp = useCallback(
    (w: number) => {
      const upper = Math.max(min, Math.min(max, window.innerWidth - reserve));
      return Math.round(Math.min(upper, Math.max(min, w)));
    },
    [min, max, reserve],
  );

  const [width, setWidth] = useState(() => {
    const saved = Number(localStorage.getItem(storageKey));
    return clamp(Number.isFinite(saved) && saved > 0 ? saved : initial);
  });
  const [dragging, setDragging] = useState(false);

  useEffect(() => {
    localStorage.setItem(storageKey, String(width));
  }, [storageKey, width]);

  // Keep the panel within bounds when the window shrinks.
  useEffect(() => {
    const onResize = () => setWidth((w) => clamp(w));
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, [clamp]);

  const onPointerDown = (e: React.PointerEvent<HTMLElement>) => {
    if (e.button !== 0) return;
    e.preventDefault();
    const handle = e.currentTarget;
    const startX = e.clientX;
    const startWidth = width;
    handle.setPointerCapture(e.pointerId);
    setDragging(true);

    const onMove = (ev: PointerEvent) => setWidth(clamp(startWidth + ev.clientX - startX));
    const onUp = () => {
      handle.removeEventListener('pointermove', onMove);
      handle.removeEventListener('pointerup', onUp);
      handle.removeEventListener('pointercancel', onUp);
      setDragging(false);
    };
    handle.addEventListener('pointermove', onMove);
    handle.addEventListener('pointerup', onUp);
    handle.addEventListener('pointercancel', onUp);
  };

  const onKeyDown = (e: React.KeyboardEvent<HTMLElement>) => {
    const next: Record<string, number> = {
      ArrowLeft: width - KEY_STEP,
      ArrowRight: width + KEY_STEP,
      Home: min,
      End: max,
    };
    if (e.key in next) {
      e.preventDefault();
      setWidth(clamp(next[e.key]));
    }
  };

  const separatorProps = {
    role: 'separator',
    'aria-orientation': 'vertical' as const,
    'aria-label': 'Resize menu',
    'aria-valuemin': min,
    'aria-valuemax': max,
    'aria-valuenow': width,
    tabIndex: 0,
    onPointerDown,
    onKeyDown,
    onDoubleClick: () => setWidth(clamp(initial)),
  };

  return { width, dragging, separatorProps };
}
