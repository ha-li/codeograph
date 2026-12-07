import { useState } from 'react';
import type { Summary } from '../../bindings/github.com/ha-li/codeograph/internal/extract/tile';
import type { Diagram } from '../../bindings/github.com/ha-li/codeograph/internal/simplify/tile';
import type { RepoSummary } from '../../bindings/github.com/ha-li/codeograph/internal/importer/tile';
import { ExtractPanel } from '../components/ExtractPanel';
import { ImportPanel } from '../components/ImportPanel';
import { RenderPanel } from '../components/RenderPanel';
import { SimplifyPanel } from '../components/SimplifyPanel';
import { WorkflowDiagram, type StageId } from '../components/WorkflowDiagram';


export function Diagrams() {
  const [stage, setStage] = useState<StageId>('import');
  const [repo, setRepo] = useState<RepoSummary | null>(null);
  // Counts imports, so each repository gets a fresh Extract panel.
  const [imports, setImports] = useState(0);
  const [graph, setGraph] = useState<Summary | null>(null);
  // Counts extractions, so each graph gets a fresh Simplify panel.
  const [extractions, setExtractions] = useState(0);
  const [diagram, setDiagram] = useState<Diagram | null>(null);
  // The diagram that was last drawn, to mark the Render step done.
  const [drawn, setDrawn] = useState<Diagram | null>(null);

  const done = new Set<StageId>();
  if (repo) done.add('import');
  if (graph) done.add('extract');
  if (diagram) done.add('simplify');
  if (diagram && drawn === diagram) done.add('render');

  const onImported = (next: RepoSummary) => {
    setRepo(next);
    // Later stages' results were of the previous repository.
    setGraph(null);
    setDiagram(null);
    setImports((n) => n + 1);
  };

  const onExtracted = (next: Summary) => {
    setGraph(next);
    setDiagram(null);
    setExtractions((n) => n + 1);
  };

  return (
    <div className="page">
      <h1 className="page-title">Diagrams</h1>
      <section className="card" aria-label="Workflow">
        <WorkflowDiagram active={stage} onSelect={setStage} done={done} />
      </section>
      {/* Stage panels stay mounted while hidden, so switching stages doesn't
          cancel work in progress. */}
      <section className="card stage-panel" aria-label="Import stage" hidden={stage !== 'import'}>
        <ImportPanel repo={repo} onImported={onImported} onContinue={() => setStage('extract')} />
      </section>
      <section className="card stage-panel" aria-label="Extract stage" hidden={stage !== 'extract'}>
        <ExtractPanel
          key={imports}
          repoName={repo?.name ?? null}
          summary={graph}
          onExtracted={onExtracted}
          onContinue={() => setStage('simplify')}
        />
      </section>
      <section className="card stage-panel" aria-label="Simplify stage" hidden={stage !== 'simplify'}>
        <SimplifyPanel
          key={`${imports}-${extractions}`}
          extracted={graph !== null}
          diagram={diagram}
          onSimplified={setDiagram}
          onContinue={() => setStage('render')}
        />
      </section>
      {/* Mounted only while shown: the canvas needs its size to fit the
          diagram, and a hidden element has none. */}
      {stage === 'render' && (
        <section className="card stage-panel" aria-label="Render stage">
          <RenderPanel diagram={diagram} onRendered={() => setDrawn(diagram)} />
        </section>
      )}
    </div>
  );
}
