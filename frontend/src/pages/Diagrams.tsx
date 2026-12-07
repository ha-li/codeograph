import { useState } from 'react';
import { ExtractPanel } from '../components/ExtractPanel';
import { ImportPanel } from '../components/ImportPanel';
import { RenderPanel } from '../components/RenderPanel';
import { SimplifyPanel } from '../components/SimplifyPanel';
import { WorkflowDiagram, type StageId } from '../components/WorkflowDiagram';
import { usePipeline, type Step } from '../hooks/usePipeline';

export function Diagrams() {
  const pipeline = usePipeline();
  const { snapshot, running } = pipeline;
  const [stage, setStage] = useState<StageId>('import');
  // Render is drawn here, not in Go: the revision of the run last drawn.
  const [drawn, setDrawn] = useState<number | null>(null);

  const done = new Set<StageId>();
  if (snapshot?.repo) done.add('import');
  if (snapshot?.extract) done.add('extract');
  if (snapshot?.diagram) done.add('simplify');
  if (snapshot?.diagram && drawn === snapshot.revision) done.add('render');

  const errorFor = (step: Step) => (pipeline.error?.step === step ? pipeline.error : null);
  // Go runs one step at a time; while one runs, the others cannot start.
  const busyFor = (step: Step) => running !== null && running !== step;

  return (
    <div className="page">
      <h1 className="page-title">Diagrams</h1>
      <section className="card" aria-label="Workflow">
        <WorkflowDiagram active={stage} onSelect={setStage} done={done} />
      </section>
      {/* Stage panels stay mounted while hidden, so their form drafts
          survive switching stages. */}
      <section className="card stage-panel" aria-label="Import stage" hidden={stage !== 'import'}>
        <ImportPanel
          repo={snapshot?.repo ?? null}
          running={running === 'import'}
          busy={busyFor('import')}
          error={errorFor('import')}
          onImportFolder={pipeline.importFolder}
          onImportURL={pipeline.importURL}
          onChooseFolder={pipeline.chooseFolder}
          onCancel={pipeline.cancel}
          onContinue={() => setStage('extract')}
        />
      </section>
      <section className="card stage-panel" aria-label="Extract stage" hidden={stage !== 'extract'}>
        <ExtractPanel
          repoName={snapshot?.repo?.name ?? null}
          summary={snapshot?.extract ?? null}
          running={running === 'extract'}
          busy={busyFor('extract')}
          error={errorFor('extract')}
          onExtract={pipeline.extract}
          onCancel={pipeline.cancel}
          onContinue={() => setStage('simplify')}
        />
      </section>
      <section className="card stage-panel" aria-label="Simplify stage" hidden={stage !== 'simplify'}>
        <SimplifyPanel
          diagram={snapshot?.diagram ?? null}
          running={running === 'detail'}
          busy={busyFor('detail')}
          error={errorFor('detail')}
          onSetDetail={pipeline.setDetail}
          onContinue={() => setStage('render')}
        />
      </section>
      {/* Mounted only while shown: the canvas needs its size to fit the
          diagram, and a hidden element has none. */}
      {stage === 'render' && (
        <section className="card stage-panel" aria-label="Render stage">
          <RenderPanel
            diagram={snapshot?.diagram ?? null}
            positions={snapshot?.positions ?? {}}
            onRendered={() => setDrawn(snapshot?.revision ?? null)}
            editing={running === 'edit'}
            busy={busyFor('edit')}
            error={errorFor('edit')}
            onMove={pipeline.move}
            onMerge={pipeline.merge}
            onSplit={pipeline.split}
            onResetLayout={pipeline.resetLayout}
          />
        </section>
      )}
    </div>
  );
}
