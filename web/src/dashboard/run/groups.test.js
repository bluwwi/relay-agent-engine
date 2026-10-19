import test from 'node:test';
import assert from 'node:assert/strict';
import { groupRuns, matchingRuns } from './groups.js';

const runs = [
  {
    goal: 'Build',
    id: 'ac12',
    status: 'active',
    submitted_at: '2026-10-16T00:00:00',
  },
  {
    goal: 'Review',
    id: 'bd34',
    status: 'completed',
    submitted_at: '2026-10-15T23:59:59',
  },
  {
    goal: 'Test',
    id: 'ab56',
    status: 'failed',
    submitted_at: '2026-10-14T18:00:00',
  },
];
test('date lanes use local calendar boundaries', () => {
  const lanes = groupRuns(runs, 'date', new Date(2026, 9, 16, 1));
  assert.deepEqual(
    lanes.map((l) => l.items[0].id),
    ['ac12', 'bd34', 'ab56'],
  );
});
test('status lanes retain every run and filtering supports IDs and goals', () => {
  assert.deepEqual(
    groupRuns(runs, 'status').map((l) => l.items[0].id),
    ['ac12', 'ab56', 'bd34'],
  );
  assert.deepEqual(matchingRuns(runs, ' AC12 '), [runs[0]]);
  assert.deepEqual(matchingRuns(runs, 'VIEW'), [runs[1]]);
});
