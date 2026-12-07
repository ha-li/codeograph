import { useEffect, useRef, useState } from 'react';
import { CancelError, type CancellablePromise } from '@wailsio/runtime';
import { Stat } from './Stat';
import { ExtractTile, type Summary, type Usage } from '../../bindings/github.com/ha-li/codeograph/internal/extract/tile';

type Status =
  | { kind: 'idle' }
  | { kind: 'running' }
  | { kind: 'error'; message: string };

interface Props {
  /** The imported repository's name, or null if nothing is imported. */
  repoName: string | null;
  /** The extraction result for this repository, if it has run. */
  summary: Summary | null;
  onExtracted: (summary: Summary) => void;
  /** Moves on to the next stage, shown once the repository is extracted. */
  onContinue?: () => void;
}

const LANGUAGE_NAMES: Record<string, string> = {
  go: 'Go',
  typescript: 'TypeScript / JavaScript',
};

/**
 * The Extract stage: read the imported repository's imports into a
 * dependency graph and summarise it. Remount it (with a new key) when the
 * repository changes; unmounting cancels a running extraction.
 */
export function ExtractPanel({ repoName, summary, onExtracted, onContinue }: Props) {
  const [status, setStatus] = useState<Status>({ kind: 'idle' });
  const call = useRef<CancellablePromise<unknown> | null>(null);

  useEffect(() => () => { call.current?.cancel(); }, []);

  if (!repoName) {
    return <p className="page-text">Import a repository first, then extract its dependencies here.</p>;
  }

  const running = status.kind === 'running';

  const run = async () => {
    if (running) return;
    const promise = ExtractTile.Extract();
    call.current = promise;
    setStatus({ kind: 'running' });
    try {
      const result = await promise;
      if (result) onExtracted(result);
      setStatus({ kind: 'idle' });
    } catch (err) {
      setStatus(err instanceof CancelError ? { kind: 'idle' } : { kind: 'error', message: errorMessage(err) });
    } finally {
      call.current = null;
    }
  };

  return (
    <div className="extract-panel">
      <div className="extract-head">
        <p className="page-text">
          Read the imports in <strong>{repoName}</strong> to find its packages and how they depend on each other.
        </p>
        <div className="import-actions">
          {running ? (
            <>
              <span className="import-running" role="status">
                <span className="spinner" aria-hidden="true" />
                Reading imports…
              </span>
              <button type="button" className="btn-secondary" onClick={() => call.current?.cancel()}>Cancel</button>
            </>
          ) : (
            <button type="button" className="btn-primary" onClick={run}>
              {summary ? 'Extract again' : 'Extract'}
            </button>
          )}
        </div>
      </div>

      {status.kind === 'error' && <p className="import-error" role="alert">{status.message}</p>}

      {summary && !running && <SummaryView summary={summary} />}
      {summary && !running && onContinue && (summary.languages?.length ?? 0) > 0 && (
        <div className="import-actions">
          <button type="button" className="btn-primary" onClick={onContinue}>Continue to Simplify</button>
        </div>
      )}
    </div>
  );
}

function SummaryView({ summary }: { summary: Summary }) {
  const languages = summary.languages ?? [];
  if (languages.length === 0) {
    return (
      <p className="page-text extract-empty">
        No Go, TypeScript or JavaScript files were found. Other languages come later.
      </p>
    );
  }
  return (
    <section className="extract-summary" aria-label="Extracted dependencies">
      <dl className="stats">
        <Stat label="Packages" value={summary.packages} />
        <Stat label="Dependencies" value={summary.dependencies} />
        <Stat label="Libraries" value={summary.externals} />
      </dl>
      <div className="count-list">
        <span className="count-title">Languages</span>
        <ul className="chips">
          {languages.map((l) => (
            <li key={l.language} className="chip">
              {LANGUAGE_NAMES[l.language] ?? l.language} <span className="chip-count">{l.files} files</span>
            </li>
          ))}
        </ul>
      </div>
      <UsageList title="Most used packages" items={summary.mostUsed} />
      <UsageList title="Top libraries" items={summary.topExternals} />
      {summary.skipped > 0 && (
        <p className="extract-note">
          {summary.skipped} {summary.skipped === 1 ? 'file was' : 'files were'} skipped: too large, unreadable or not valid code.
        </p>
      )}
    </section>
  );
}

function UsageList({ title, items }: { title: string; items: Usage[] | null }) {
  if (!items || items.length === 0) return null;
  return (
    <div className="usage">
      <span className="count-title">{title}</span>
      <ol className="usage-list">
        {items.map((u) => (
          <li key={`${u.language}:${u.name}`} className="usage-item">
            {/* Right-to-left so long paths keep their end; the marks keep
                the name itself in order (see .folder-path). */}
            <span className="usage-name" title={u.name}>{`\u200E${u.name}\u200E`}</span>
            <span className="usage-count">used by {u.usedBy}</span>
          </li>
        ))}
      </ol>
    </div>
  );
}

function errorMessage(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  return String(err);
}
