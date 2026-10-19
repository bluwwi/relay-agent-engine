export function matchingRuns(runs, query) {
  const needle = query.trim().toLowerCase();
  return runs.filter(
    (r) => r.goal.toLowerCase().includes(needle) || r.id.includes(needle),
  );
}

export function groupRuns(runs, grouping, now = new Date()) {
  if (grouping === 'status') {
    const lanes = [
      ['active', 'Running'],
      ['failed', 'Failed'],
      ['completed', 'Completed'],
    ];
    for (const status of new Set(runs.map((r) => r.status))) {
      if (!lanes.some(([key]) => key === status)) lanes.push([status, status]);
    }
    return lanes.map(([key, title]) => ({
      key,
      title,
      items: runs.filter((r) => r.status === key),
    }));
  }
  const today = new Date(now);
  today.setHours(0, 0, 0, 0);
  const yesterday = new Date(today);
  yesterday.setDate(today.getDate() - 1);
  const lanes = [
    { key: 'today', title: 'Today', items: [] },
    { key: 'yesterday', title: 'Yesterday', items: [] },
    { key: 'earlier', title: 'Earlier', items: [] },
  ];
  for (const run of runs) {
    const date = new Date(run.submitted_at);
    const lane = date >= today ? 0 : date >= yesterday ? 1 : 2;
    lanes[lane].items.push(run);
  }
  return lanes;
}
