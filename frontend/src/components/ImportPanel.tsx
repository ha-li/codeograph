import { useEffect, useRef, useState } from 'react';
import { CancelError, type CancellablePromise } from '@wailsio/runtime';
import { ImportTile, type RepoSummary } from '../../bindings/github.com/ha-li/codeograph/internal/importer/tile';

type Mode = 'folder' | 'url';

type Status =
  | { kind: 'idle' }
  | { kind: 'running' }
  | { kind: 'error'; message: string };

interface Props {
  /** The current repository, if one has been imported. */
  repo: RepoSummary | null;
  onImported: (repo: RepoSummary) => void;
  /** Moves on to the next stage, shown once a repository is imported. */
  onContinue?: () => void;
}

/** The Import stage: choose a local folder or a repository URL, then import it. */
export function ImportPanel({ repo, onImported, onContinue }: Props) {
  const [mode, setMode] = useState<Mode>('url');
  const [folder, setFolder] = useState('');
  const [url, setUrl] = useState('');
  const [branch, setBranch] = useState('');
  const [status, setStatus] = useState<Status>({ kind: 'idle' });
  const call = useRef<CancellablePromise<unknown> | null>(null);

  // Cancel a running import if the panel goes away.
  useEffect(() => () => { call.current?.cancel(); }, []);

  const running = status.kind === 'running';
  const ready = mode === 'folder' ? folder !== '' : url.trim() !== '';

  const chooseFolder = async () => {
    try {
      const chosen = await ImportTile.ChooseFolder();
      if (chosen) {
        setFolder(chosen);
        setStatus({ kind: 'idle' });
      }
    } catch (err) {
      setStatus({ kind: 'error', message: errorMessage(err) });
    }
  };

  const runImport = async () => {
    if (!ready || running) return;
    const promise = mode === 'folder'
      ? ImportTile.ImportFolder(folder)
      : ImportTile.ImportURL(url.trim(), branch.trim());
    call.current = promise;
    setStatus({ kind: 'running' });
    try {
      const summary = await promise;
      if (summary) onImported(summary);
      setStatus({ kind: 'idle' });
    } catch (err) {
      setStatus(err instanceof CancelError ? { kind: 'idle' } : { kind: 'error', message: errorMessage(err) });
    } finally {
      call.current = null;
    }
  };

  const cancel = () => { call.current?.cancel(); };

  return (
    <div className="import-panel">
      <div className="segmented" role="radiogroup" aria-label="Import from">
        {(['url', 'folder'] as const).map((m) => (
          <button
            key={m}
            type="button"
            role="radio"
            aria-checked={mode === m}
            className={'segment' + (mode === m ? ' is-selected' : '')}
            disabled={running}
            onClick={() => { setMode(m); setStatus({ kind: 'idle' }); }}
          >
            {m === 'url' ? 'URL' : 'Folder'}
          </button>
        ))}
      </div>

      <form
        className="import-form"
        onSubmit={(e) => { e.preventDefault(); runImport(); }}
      >
        {mode === 'url' ? (
          <>
            <label className="field">
              <span className="field-label">Repository URL</span>
              <input
                className="text-input"
                type="text"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://github.com/owner/repo.git"
                autoComplete="off"
                spellCheck={false}
                disabled={running}
              />
            </label>
            <label className="field field-narrow">
              <span className="field-label">Branch <span className="field-optional">(optional)</span></span>
              <input
                className="text-input"
                type="text"
                value={branch}
                onChange={(e) => setBranch(e.target.value)}
                placeholder="default"
                autoComplete="off"
                spellCheck={false}
                disabled={running}
              />
            </label>
          </>
        ) : (
          <div className="field">
            <span className="field-label">Folder</span>
            <div className="folder-row">
              <button type="button" className="btn-secondary" onClick={chooseFolder} disabled={running}>
                Choose folder…
              </button>
              <span className={'folder-path' + (folder ? '' : ' is-empty')} title={folder || undefined}>
                {/* The element is right-to-left so a long path loses its start,
                    not its end. Left-to-right marks keep the path itself in
                    order; without them the leading "/" moves to the end. */}
                {folder ? `\u200E${folder}\u200E` : 'No folder chosen'}
              </span>
            </div>
          </div>
        )}

        <div className="import-actions">
          {running ? (
            <>
              <span className="import-running" role="status">
                <span className="spinner" aria-hidden="true" />
                {mode === 'url' ? 'Cloning…' : 'Reading files…'}
              </span>
              <button type="button" className="btn-secondary" onClick={cancel}>Cancel</button>
            </>
          ) : (
            <button type="submit" className="btn-primary" disabled={!ready}>Import</button>
          )}
        </div>
      </form>

      {status.kind === 'error' && (
        <p className="import-error" role="alert">{status.message}</p>
      )}

      {repo && !running && <RepoSummaryView repo={repo} />}
      {repo && !running && onContinue && (
        <div className="import-actions">
          <button type="button" className="btn-primary" onClick={onContinue}>Continue to Extract</button>
        </div>
      )}
    </div>
  );
}

function RepoSummaryView({ repo }: { repo: RepoSummary }) {
  return (
    <section className="repo-summary" aria-label="Imported repository">
      <div className="repo-head">
        <span className="repo-name">{repo.name}</span>
        <span className="repo-stats">
          {repo.fileCount.toLocaleString()} {repo.fileCount === 1 ? 'file' : 'files'} · {formatBytes(repo.totalBytes)}
        </span>
      </div>
      <div className="repo-source" title={repo.source}>{repo.source}</div>
      <CountList title="Top folders" counts={repo.topFolders} />
      <CountList title="File types" counts={repo.fileTypes} />
    </section>
  );
}

function CountList({ title, counts }: { title: string; counts: RepoSummary['topFolders'] }) {
  if (!counts || counts.length === 0) return null;
  return (
    <div className="count-list">
      <span className="count-title">{title}</span>
      <ul className="chips">
        {counts.map((c) => (
          <li key={c.name} className="chip">
            {c.name} <span className="chip-count">{c.files}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

function errorMessage(err: unknown): string {
  if (err instanceof Error && err.message) return err.message;
  return String(err);
}

function formatBytes(n: number): string {
  const units = ['B', 'KB', 'MB', 'GB'];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${n < 10 && i > 0 ? n.toFixed(1) : Math.round(n)} ${units[i]}`;
}
