import test from 'node:test';
import assert from 'node:assert/strict';
import { fromInspection } from './snapshot.js';
import { layoutTree } from './layout.js';

test('completed child remains selectable after root replay and truncated event history', () => {
  const view = {
    id: 'r',
    goal: 'prepare report',
    status: 'completed',
    tokens: 18,
    effects: [],
    tasks: [
      {
        id: 'root',
        parent_id: null,
        prompt: 'report',
        status: 'completed',
        attempt: 1,
        result: 'done',
      },
      {
        id: 'part',
        parent_id: 'root',
        prompt: 'research',
        status: 'completed',
        attempt: 0,
        result: 'notes',
      },
    ],
    events: [{ seq: 212, type: 'task_replayed', payload: { task_id: 'root' } }],
  };
  const run = fromInspection(view);
  assert.deepEqual(
    layoutTree(run)
      .nodes.map((n) => n.id)
      .sort(),
    ['part', 'root'],
  );
  assert.equal(run.tasks.part.result, 'notes');
  assert.equal(run.tokens, 18);
});
