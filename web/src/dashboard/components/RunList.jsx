import { taskLabel } from '../run/labels';
import { ago } from '../format';
import { useState } from 'react';
import { Search } from 'lucide-react';
import { matchingRuns } from '../run/groups';

export default function RunList({
  runs,
  selectedId,
  search = false,
  onSelect,
}) {
  const [query, setQuery] = useState('');
  const visible = matchingRuns(runs, query);
  return (
    <>
      {search && (
        <label className="search">
          <Search />
          <input
            type="search"
            aria-label="Search runs"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search by goal or run ID"
          />
        </label>
      )}
      <nav
        className="recent"
        aria-label={search ? 'Search results' : 'Recent runs'}
      >
        {visible.map((run) => (
          <a
            key={run.id}
            href={'#/runs/' + run.id}
            data-status={run.status}
            onClick={onSelect}
            aria-current={run.id === selectedId ? 'page' : undefined}
            title={run.goal}
          >
            <i className="swatch-dot" aria-label={run.status} />
            <span>{taskLabel(run.goal)}</span>
            {search && <small>{ago(run.submitted_at)}</small>}
          </a>
        ))}
        {!visible.length && (
          <p className="muted">{query ? 'No matching runs' : 'No runs yet'}</p>
        )}
      </nav>
    </>
  );
}
