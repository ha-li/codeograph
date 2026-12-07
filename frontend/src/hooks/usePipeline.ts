import { useCallback, useEffect, useRef, useState } from 'react';
import { CancelError, type CancellablePromise } from '@wailsio/runtime';
import { PipelineTile } from '../../bindings/github.com/ha-li/codeograph/internal/pipeline/tile';
import type { Snapshot as GoSnapshot } from '../../bindings/github.com/ha-li/codeograph/internal/pipeline';
import { errorMessage } from '../labels';
import { normalize, type Snapshot } from '../pipeline';

/** A step the page can ask the pipeline for; "edit" changes the drawing. */
export type Step = 'import' | 'extract' | 'detail' | 'edit';

export interface Pipeline {
  /** The current run, as Go last reported it; null until first loaded. */
  snapshot: Snapshot | null;
  /** The step this page is waiting on, if any. */
  running: Step | null;
  /** Why the last step failed; cleared when the next one starts. */
  error: { step: Step; message: string } | null;
  importFolder(folder: string): void;
  importURL(url: string, branch: string): void;
  extract(): void;
  setDetail(detail: number): void;
  /**
   * Records where the user dropped a box. The held snapshot's positions
   * take the move at once, as Go records it, without a new diagram, so the
   * drawing is not laid out again.
   */
  move(id: string, x: number, y: number): void;
  /** Joins boxes into one. */
  merge(ids: string[]): void;
  /** Undoes the merge that made a box. */
  split(id: string): void;
  /** Forgets where the user moved boxes. */
  resetLayout(): void;
  /** Cancels the running step. */
  cancel(): void;
  /** Opens the folder picker: the chosen folder, or "" if cancelled. */
  chooseFolder(): Promise<string>;
}

/**
 * The diagram pipeline, owned by the Go session. Each step returns the
 * session's snapshot of the whole run, which this hook keeps: the page shows
 * it and stores nothing of its own. A snapshot older than the one held is
 * ignored. Leaving the page cancels the running step; coming back reloads
 * the run.
 */
export function usePipeline(): Pipeline {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [running, setRunning] = useState<Step | null>(null);
  const [error, setError] = useState<Pipeline['error']>(null);
  const call = useRef<CancellablePromise<unknown> | null>(null);

  const accept = useCallback((next: GoSnapshot) => {
    setSnapshot((held) => (held && held.revision > next.revision ? held : normalize(next)));
  }, []);

  useEffect(() => {
    PipelineTile.Snapshot().then(accept, (err) => setError({ step: 'import', message: errorMessage(err) }));
    return () => { call.current?.cancel(); };
  }, [accept]);

  const run = useCallback(async (step: Step, start: () => CancellablePromise<GoSnapshot>) => {
    const promise = start();
    call.current = promise;
    setRunning(step);
    setError(null);
    try {
      accept(await promise);
    } catch (err) {
      if (!(err instanceof CancelError)) setError({ step, message: errorMessage(err) });
    } finally {
      if (call.current === promise) {
        call.current = null;
        setRunning(null);
      }
    }
  }, [accept]);

  return {
    snapshot,
    running,
    error,
    importFolder: (folder) => run('import', () => PipelineTile.ImportFolder(folder)),
    importURL: (url, branch) => run('import', () => PipelineTile.ImportURL(url, branch)),
    extract: () => run('extract', () => PipelineTile.Extract()),
    setDetail: (detail) => run('detail', () => PipelineTile.SetDetail(detail)),
    move: (id, x, y) => {
      setSnapshot((held) => held && { ...held, positions: { ...held.positions, [id]: { x, y } } });
      PipelineTile.Move(id, x, y).catch((err) => {
        setError({ step: 'edit', message: errorMessage(err) });
        // Show what Go has, not the move it refused.
        PipelineTile.Snapshot().then((next) => setSnapshot(normalize(next)), () => {});
      });
    },
    merge: (ids) => run('edit', () => PipelineTile.Merge(ids)),
    split: (id) => run('edit', () => PipelineTile.Split(id)),
    resetLayout: () => run('edit', () => PipelineTile.ResetLayout()),
    cancel: () => { call.current?.cancel(); },
    chooseFolder: async () => {
      try {
        return await PipelineTile.ChooseFolder();
      } catch (err) {
        setError({ step: 'import', message: errorMessage(err) });
        return '';
      }
    },
  };
}
