import { useState } from 'react';
import type { RepoSummary } from '../../bindings/github.com/ha-li/codeograph/internal/importer/tile';
import { ImportPanel } from '../components/ImportPanel';
import { WorkflowDiagram, type StageId } from '../components/WorkflowDiagram';

const COMING_SOON: Record<Exclude<StageId, 'import'>, string> = {
  extract: 'Extract will read the imported repository’s imports, manifests and infra files.',
  simplify: 'Simplify will group the extracted files into components.',
  render: 'Render will lay out and draw the architecture diagram.',
};

export function Diagrams() {
  const [stage, setStage] = useState<StageId>('import');
  const [repo, setRepo] = useState<RepoSummary | null>(null);
  const done = new Set<StageId>(repo ? ['import'] : []);

  return (
    <div className="page">
      <h1 className="page-title">Diagrams</h1>
      <section className="card" aria-label="Workflow">
        <WorkflowDiagram active={stage} onSelect={setStage} done={done} />
      </section>
      {/* The import panel stays mounted while hidden, so switching stages
          doesn't cancel an import in progress. */}
      <section className="card stage-panel" aria-label="Import stage" hidden={stage !== 'import'}>
        <ImportPanel repo={repo} onImported={setRepo} />
      </section>
      {stage !== 'import' && (
        <section className="card stage-panel" aria-label={`${stage} stage`}>
          <p className="page-text">{COMING_SOON[stage]}</p>
        </section>
      )}
    </div>
  );
}
