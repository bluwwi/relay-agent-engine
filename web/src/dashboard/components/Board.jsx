// Adapted for Relay from OrchestratorInc/agent-orchestrator, Apache-2.0. See public/licenses.
import { useState } from 'react';
import { Columns3, List, Search, ChevronDown, Layers } from 'lucide-react';
import { groupRuns, matchingRuns } from '../run/groups';
import RunCard from './RunCard';

export default function Board({ runs, query, setQuery }) {
  const [grouping, setGrouping] = useState(
    () => localStorage.getItem('relay.group') || 'date',
  );
  const [view, setView] = useState(
    () => localStorage.getItem('relay.view') || 'board',
  );
  const filtered = matchingRuns(runs, query);
  const lanes = groupRuns(filtered, grouping);
  return (
    <section className="board-page">
      <div className="toolbar">
        <label className="search">
          <Search />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Filter runs"
            aria-label="Filter runs"
          />
        </label>
        <label className="group-select">
          <Layers />
          <select
            value={grouping}
            aria-label="Group runs"
            onChange={(e) => {
              setGrouping(e.target.value);
              localStorage.setItem('relay.group', e.target.value);
            }}
          >
            <option value="date">Date</option>
            <option value="status">Status</option>
          </select>
          <ChevronDown />
        </label>
        <div className="segments" role="group" aria-label="Layout">
          {[
            [Columns3, 'board'],
            [List, 'list'],
          ].map(([Icon, label]) => (
            <button
              key={label}
              aria-label={label + ' view'}
              title={label + ' view'}
              aria-pressed={view === label}
              onClick={() => {
                setView(label);
                localStorage.setItem('relay.view', label);
              }}
            >
              <Icon />
            </button>
          ))}
        </div>
      </div>
      {!filtered.length ? (
        <div className="empty">
          <h2>{query ? 'No matching runs' : 'No runs yet'}</h2>
          {query ? (
            <button onClick={() => setQuery('')}>Clear filter</button>
          ) : (
            <p>Start a new run to see its progress here.</p>
          )}
        </div>
      ) : (
        <div className={'lanes ' + view}>
          {lanes.map(({ key, title, items }) => (
            <section className="lane" key={key} data-lane={key}>
              <header>
                <i className="swatch-dot" />
                <h2>{title}</h2>
                <span>{items.length}</span>
              </header>
              <div className="cards">
                {items.map((run) => (
                  <RunCard key={run.id} run={run} />
                ))}
                {!items.length && <p className="muted">No runs</p>}
              </div>
            </section>
          ))}
        </div>
      )}
    </section>
  );
}
