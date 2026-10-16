import { useEffect, useState } from 'react';
import { listRuns } from '../api.js';
import { taskLabel } from '../run/labels.js';
import { ago, statusText } from '../format.js';

const REFRESH_MS = 4000;

export default function RunList({ selectedId, onSelect, refreshKey }) {
  const [runs, setRuns] = useState(null);
  const [error, setError] = useState('');
  const [filter, setFilter] = useState('');

  useEffect(() => {
    let controller = new AbortController();
    const load = () => {
      controller.abort();
      controller = new AbortController();
      listRuns(controller.signal)
        .then((list) => {
          setRuns(list);
          setError('');
        })
        .catch((err) => {
          if (err.name !== 'AbortError') setError('Coordinator unreachable');
        });
    };
    load();
    const timer = setInterval(load, REFRESH_MS);
    return () => {
      clearInterval(timer);
      controller.abort();
    };
  }, [refreshKey]);

  return (
    <nav className="runs" aria-label="Runs">
      <h2>Runs</h2>
      <input type="search" aria-label="Filter runs" placeholder="Filter runs" value={filter} onChange={event => setFilter(event.target.value)} />
      {error && <p className="runs-error">{error}</p>}
      {runs === null && !error && <p className="muted">Loading…</p>}
      {runs?.length === 0 && <p className="muted">No runs yet. Start one above.</p>}
      <ul>
        {runs?.filter(run => (run.goal + run.id).toLowerCase().includes(filter.trim().toLowerCase())).map((run) => (
          <li key={run.id}>
            <button
              type="button"
              className={`run-item${run.id === selectedId ? ' run-item-selected' : ''}`}
              onClick={() => onSelect(run.id)}
              aria-current={run.id === selectedId ? 'page' : undefined}
              title={`${statusText[run.status]} · ${taskLabel(run.goal)}`}
            >
              <span className={`status-dot status-dot-${run.status}`} aria-hidden="true" />
              <span className="sr-only">{statusText[run.status]}: </span>
              <span className="run-item-goal">{taskLabel(run.goal)}</span>
              <span className="run-item-when">{ago(run.submitted_at)}</span>
            </button>
          </li>
        ))}
      </ul>
    </nav>
  );
}
