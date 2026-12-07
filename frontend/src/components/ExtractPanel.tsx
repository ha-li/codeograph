import { Stat } from './Stat';
import { count, languageName } from '../labels';
import type { ExtractSummary, Usage } from '../pipeline';

interface Props {
  /** The imported repository's name, or null if nothing is imported. */
  repoName: string | null;
  /** The extraction of this repository, if it has run. */
  summary: ExtractSummary | null;
  /** An extraction is running. */
  running: boolean;
  /** Another step is running, so an extraction cannot start. */
  busy: boolean;
  /** Why the last extraction failed, if it did. */
  error: { message: string } | null;
  onExtract: () => void;
  onCancel: () => void;
  /** Moves on to the next stage, shown once something was extracted. */
  onContinue: () => void;
}

/**
 * The Extract stage: read the imported repository's imports into a
 * dependency graph and summarise it.
 */
export function ExtractPanel({ repoName, summary, running, busy, error, onExtract, onCancel, onContinue }: Props) {
  if (!repoName) {
    return <p className="page-text">Import a repository first, then extract its dependencies here.</p>;
  }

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
              <button type="button" className="btn-secondary" onClick={onCancel}>Cancel</button>
            </>
          ) : (
            <button type="button" className="btn-primary" onClick={onExtract} disabled={busy}>
              {summary ? 'Extract again' : 'Extract'}
            </button>
          )}
        </div>
      </div>

      {error && <p className="import-error" role="alert">{error.message}</p>}

      {summary && !running && <SummaryView summary={summary} />}
      {summary && !running && summary.languages.length > 0 && (
        <div className="import-actions">
          <button type="button" className="btn-primary" onClick={onContinue}>Continue to Simplify</button>
        </div>
      )}
    </div>
  );
}

function SummaryView({ summary }: { summary: ExtractSummary }) {
  const languages = summary.languages;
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
        {summary.calls > 0 && <Stat label="Frontend calls" value={summary.calls} />}
        <Stat label="Libraries" value={summary.externals} />
      </dl>
      <div className="count-list">
        <span className="count-title">Languages</span>
        <ul className="chips">
          {languages.map((l) => (
            <li key={l.language} className="chip">
              {languageName(l.language)} <span className="chip-count">{count(l.files, 'file')}</span>
            </li>
          ))}
        </ul>
      </div>
      <UsageList title="Most used packages" items={summary.mostUsed} />
      <UsageList title="Top libraries" items={summary.topExternals} />
      {summary.skipped > 0 && (
        <p className="extract-note">
          {count(summary.skipped, 'file was', 'files were')} skipped: too large, unreadable or not valid code.
        </p>
      )}
    </section>
  );
}

function UsageList({ title, items }: { title: string; items: Usage[] }) {
  if (items.length === 0) return null;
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
