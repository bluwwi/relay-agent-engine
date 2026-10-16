import { request } from '../api.ts';

export function listRuns(signal) {
  return request('/runs', { signal });
}
export function getCluster(signal) {
  return request('/cluster', { signal });
}
export async function createRun(goal) {
  const run = await request('/runs', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({goal}),
  });
  return run.run_id;
}
