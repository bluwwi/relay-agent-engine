import { taskLabel } from '../run/labels.js';
import { workerColor } from '../run/workers.js';
import { silence, visibleWorkers } from './clusterView.js';

// ClusterPanel is one slim bar of what the coordinator reports about the
// cluster: a chip per worker saying what it holds, then queue depth, dead
// letters (only when there are any) and model-call permits. When the
//
// tasks (the open run's tasks, if any) names the tasks it can, and onSelectTask
// jumps to one of them in the tree.
export default function ClusterPanel({ cluster, error, runId, tasks, onSelectTask }) {
  if (!cluster) {
    return <section className="cluster cluster-loading">{error || 'Reading the cluster…'}</section>;
  }
  const { shown, hidden } = visibleWorkers(cluster.workers);
  return (
    <section className="cluster" aria-label="Cluster">
      <ul className="cluster-workers" aria-label="Workers">
        {shown.map((worker) => (
          <WorkerChip
            key={worker.id}
            worker={worker}
            runId={runId}
            tasks={tasks}
            onSelectTask={onSelectTask}
          />
        ))}
        {shown.length === 0 && <li className="muted">No workers have reported in.</li>}
        {hidden > 0 && (
          <li
            className="cluster-hidden"
            title={`${hidden} ${hidden === 1 ? 'worker has' : 'workers have'} not reported in for over five minutes and ${hidden === 1 ? 'holds' : 'hold'} no tasks, so ${hidden === 1 ? "it isn't" : "they aren't"} shown.`}
          >
            {hidden} offline
          </li>
        )}
      </ul>

      <dl className="cluster-stats">
        <div><dt>Online</dt><dd>{shown.filter(w => w.alive).length}</dd></div>
        <div><dt>In flight</dt><dd>{shown.filter(w => w.alive).reduce((n,w) => n+w.in_flight,0)}</dd></div>
      </dl>
      {error && <p className="cluster-down">{error}: showing the last answer</p>}
    </section>
  );
}

function WorkerChip({ worker, runId, tasks, onSelectTask }) {
  const held = worker.tasks ?? [];
  const first = held[0];
  const known = first && first.run_id === runId ? tasks?.[first.task_id] : null;
  const state = worker.alive ? '' : `silent ${silence(worker.last_heartbeat)}`;

  return (
    <li
      className={`chip${worker.alive ? '' : ' chip-dead'}`}
      style={{ '--worker': workerColor(worker.id) }}
      title={chipTitle(worker, held)}
    >
      <span className="chip-dot" aria-hidden="true" />
      <span className="chip-name">{worker.id}</span>
      <span className="chip-doing">
        {state && <span className="chip-state">{state}</span>}
        {!first && <span className="muted">{worker.alive ? (worker.in_flight ? worker.in_flight+' in flight' : 'idle') : 'holds nothing'}</span>}
        {first &&
          (known ? (
            <button type="button" className="link" onClick={() => onSelectTask?.(first.task_id)}>
              {taskLabel(known.prompt)}
            </button>
          ) : (
            <a className="link" href={`#/runs/${first.run_id}`}>
              another run
            </a>
          ))}
        {first?.attempt > 0 && <span className="badge badge-attempt">attempt {first.attempt + 1}</span>}
        {held.length > 1 && <span className="muted">+{held.length - 1}</span>}
      </span>
    </li>
  );
}

// chipTitle says in full what the chip abbreviates.
function chipTitle(worker, held) {
  const lines = [`${worker.id}: ${worker.alive ? 'alive' : `silent for ${silence(worker.last_heartbeat)}`}`];
  if (held.length === 0) lines.push(worker.alive ? worker.in_flight+' in flight' : 'Holds nothing');
  if (!worker.alive && held.length > 0) lines.push('Still holds a lease; its task goes back to the queue when it expires.');
  return lines.join('\n');
}
