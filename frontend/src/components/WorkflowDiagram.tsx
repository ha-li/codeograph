import type { ReactNode } from 'react';

export type StageId = 'import' | 'extract' | 'simplify' | 'render';

interface Stage {
  id: StageId;
  label: string;
  description: string;
  icon: ReactNode;
}

const iconProps = {
  viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2,
  strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const,
  'aria-hidden': true,
};

// The stages a repository goes through to become a diagram. See
// repo-architecture-diagram-plan.md (acquire, extract, abstract, render).
const STAGES: Stage[] = [
  {
    id: 'import',
    label: 'Import',
    description: 'Clone a repository or open a folder',
    icon: <svg {...iconProps}><path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M5 21h14"/></svg>,
  },
  {
    id: 'extract',
    label: 'Extract',
    description: 'Read imports, manifests and infra files',
    icon: <svg {...iconProps}><path d="m8 7-5 5 5 5"/><path d="m16 7 5 5-5 5"/><path d="m14 4-4 16"/></svg>,
  },
  {
    id: 'simplify',
    label: 'Simplify',
    description: 'Group files into components',
    icon: <svg {...iconProps}><path d="M3 4h18l-7 8v6l-4 2v-8z"/></svg>,
  },
  {
    id: 'render',
    label: 'Render',
    description: 'Lay out and draw the diagram',
    icon: <svg {...iconProps}><rect x="3" y="3" width="7" height="6" rx="1"/><rect x="14" y="15" width="7" height="6" rx="1"/><rect x="14" y="3" width="7" height="6" rx="1"/><path d="M10 6h4M17.5 9v6"/></svg>,
  },
];

interface Props {
  /** The selected stage, whose panel is showing. */
  active: StageId;
  onSelect: (id: StageId) => void;
  /** Stages that have finished. */
  done: ReadonlySet<StageId>;
}

/**
 * The import-to-render pipeline, drawn as a row of connected steps. Click a
 * step to select it. Each step's description shows as a tooltip on hover or
 * keyboard focus.
 */
export function WorkflowDiagram({ active, onSelect, done }: Props) {
  return (
    <ol className="workflow" aria-label="Diagram workflow">
      {STAGES.map((stage) => {
        const isActive = stage.id === active;
        const isDone = done.has(stage.id);
        return (
          <li
            key={stage.id}
            className={'workflow-step' + (isActive ? ' is-active' : '') + (isDone ? ' is-done' : '')}
          >
            <button
              type="button"
              className="workflow-target"
              aria-current={isActive ? 'step' : undefined}
              aria-describedby={`workflow-tip-${stage.id}`}
              onClick={() => onSelect(stage.id)}
            >
              <span className="workflow-node">
                {stage.icon}
                {isDone && (
                  <span className="workflow-check" aria-label="done">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m5 12 5 5 9-10"/></svg>
                  </span>
                )}
              </span>
              <span className="workflow-label">{stage.label}</span>
              <span className="workflow-tip" role="tooltip" id={`workflow-tip-${stage.id}`}>
                {stage.description}
              </span>
            </button>
          </li>
        );
      })}
    </ol>
  );
}
