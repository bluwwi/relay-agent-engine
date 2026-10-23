import { useMemo, useState } from 'react';
import { useFeed } from '../../useFeed.ts';
import { request } from '../../api.ts';
import { fromInspection } from '../run/snapshot.js';
import { count, statusText } from '../format.js';
import { taskLabel } from '../run/labels.js';
import { isFinished } from '../run/runModel.js';
import ClusterPanel from '../cluster/ClusterPanel.jsx';
import TaskTree from './TaskTree.jsx';
import TaskDetail from './TaskDetail.jsx';
import RunDrawer from './RunDrawer.jsx';

export default function RunView({ runId, cluster }) {
  const [revision, refresh] = useState(0);
  const { data, error } = useFeed(
    '/runs/' + encodeURIComponent(runId) + '/inspection',
    revision,
  );
  const run = useMemo(() => (data ? fromInspection(data) : null), [data]);
  const [selected, select] = useState(null);
  const [pending, setPending] = useState(false);
  const [notice, setNotice] = useState('');
  if (!run)
    return (
      <section className="run">
        <ClusterPanel {...cluster} />
        <p role="status">{error || 'Loading run…'}</p>
      </section>
    );
  const root = run.tasks[run.rootId];
  const active = run.tasks[selected] ?? root;
  const tasks = Object.values(run.tasks);
  const effects = data.effects.map((e) => ({
    ...e,
    tool: e.tool_name,
    step: e.step_seq,
    done: e.result !== null,
    stale: e.result === null && run.tasks[e.task_id]?.status === 'dead',
    target: e.result?.path ?? '',
  }));
  const files = [
    ...new Set(
      effects
        .filter((e) => e.tool === 'write_file' && e.done && e.target)
        .map((e) => e.target),
    ),
  ];
  const workers = (cluster.cluster?.workers ?? []).map((w) => ({
    ...w,
    tasks: tasks
      .filter((t) => t.status === 'running' && t.workerId === w.id)
      .map((t) => ({ task_id: t.id, run_id: runId, attempt: t.attempt })),
  }));
  async function replay() {
    setPending(true);
    try {
      await request('/tasks/' + root.id + '/replay', { method: 'POST' });
      setNotice('Replay accepted');
      refresh((n) => n + 1);
    } catch (e) {
      setNotice(String(e));
    } finally {
      setPending(false);
    }
  }
  return (
    <section className="run">
      <ClusterPanel
        {...cluster}
        cluster={cluster.cluster && { ...cluster.cluster, workers }}
        runId={runId}
        tasks={run.tasks}
        onSelectTask={select}
      />
      <header className="run-head">
        <div className="run-title">
          <h1>{taskLabel(run.goal)}</h1>
          <p className="run-sub">
            <span className={'pill pill-' + run.status}>
              {statusText[run.status]}
            </span>
            <span>
              {tasks.filter(isFinished).length}/{count(tasks.length, 'task')}{' '}
              finished
            </span>
            <span>{count(run.tokens, 'token')}</span>
          </p>
        </div>
        <div className="run-actions">
          <span
            className={
              'connection connection-' + (error ? 'reconnecting' : 'polling')
            }
          >
            <span className="dot" /> {error ? 'Reconnecting' : 'Live'}
          </span>
          {root?.status === 'dead' && (
            <button type="button" disabled={pending} onClick={replay}>
              Replay root
            </button>
          )}
        </div>
      </header>
      {error && <p role="alert">{error}</p>}
      {notice && <p role="status">{notice}</p>}
      <div className="run-body">
        <TaskTree run={run} selectedId={active?.id} onSelect={select} />
        <TaskDetail
          task={active}
          isRoot={active === root}
          answer={root?.result}
        />
      </div>
      <RunDrawer
        ledger={{ effects, error: '' }}
        files={files}
        tasks={run.tasks}
        events={data.events}
        runId={runId}
        onSelectTask={select}
      />
    </section>
  );
}
