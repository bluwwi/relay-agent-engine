// Adapted for Relay from OrchestratorInc/agent-orchestrator, Apache-2.0. See public/licenses.
import {
  Copy,
  Check,
  Clock3,
  CircleCheck,
  CircleX,
  LoaderCircle,
} from 'lucide-react';
import { useState } from 'react';
import { statusText } from '../format';
import { taskLabel } from '../run/labels';

export default function RunCard({ run }) {
  const [copied, setCopied] = useState(false);
  const Icon =
    run.status === 'completed'
      ? CircleCheck
      : run.status === 'active'
        ? LoaderCircle
        : CircleX;
  async function copy() {
    try {
      await navigator.clipboard.writeText(run.id);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      window.prompt('Copy run ID', run.id);
    }
  }
  const submitted = new Date(run.submitted_at);
  return (
    <article className="run-card" data-status={run.status}>
      <a href={'#/runs/' + run.id} title={run.goal}>
        <span className="card-goal">{taskLabel(run.goal)}</span>
        <span className="card-id">{run.id.slice(0, 8)}</span>
        <span className="card-state">
          <Icon />
          {statusText[run.status] ?? run.status}
        </span>
        <time dateTime={run.submitted_at} title={submitted.toLocaleString()}>
          <Clock3 />
          {submitted.toLocaleString(undefined, {
            month: 'short',
            day: 'numeric',
            hour: '2-digit',
            minute: '2-digit',
          })}
        </time>
      </a>
      <button
        className="copy-id icon-button"
        aria-label={copied ? 'Copied' : 'Copy run ID'}
        title="Copy run ID"
        onClick={copy}
      >
        {copied ? <Check /> : <Copy />}
      </button>
    </article>
  );
}
