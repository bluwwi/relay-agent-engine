import { initialRun, applyEvent } from './runModel.js';

export function fromInspection(view) {
  let run = initialRun(view.id);
  // Seed the entire tree before applying the bounded event window.
  for (const row of view.tasks) {
    run = applyEvent(run, {
      seq: run.lastSeq + 1,
      type: row.parent_id ? 'task_created' : 'run_submitted',
      payload: {
        task_id: row.id,
        parent_id: row.parent_id,
        prompt: row.prompt,
        goal: row.prompt,
        model_tier: row.model_tier,
      },
    });
  }
  run.lastSeq = 0;
  for (const event of [...view.events].sort((a, b) => a.seq - b.seq)) {
    if (event.seq <= run.lastSeq) continue;
    if (event.type === 'task_requeued') {
      run.lastSeq = event.seq;
      const task = run.tasks[event.payload?.task_id];
      if (task)
        task.timeline.push({
          kind: 'requeued',
          expired: event.payload.previous_status === 'running',
        });
    } else if (event.type === 'task_replayed') {
      run.lastSeq = event.seq;
      const task = run.tasks[event.payload?.task_id];
      if (task) task.timeline.push({ kind: 'replayed' });
    } else {
      run = applyEvent(run, event);
    }
  }
  for (const row of view.tasks) {
    const t = run.tasks[row.id];
    Object.assign(t, {
      status: row.status,
      prompt: row.prompt,
      result: row.result,
      error: row.error,
      tier: row.model_tier,
      attempt: row.attempt,
      workerId: row.assigned_worker || t.workerId,
      tools: view.effects.filter((e) => e.task_id === row.id).length,
    });
  }
  return {
    ...run,
    goal: view.goal,
    status: view.status,
    tokens: view.tokens,
    caughtUp: true,
  };
}
