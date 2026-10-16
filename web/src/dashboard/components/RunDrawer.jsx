import { useState } from 'react';
import EffectsPanel from './EffectsPanel.jsx';
import { Receipts } from '../../Receipts.tsx';
import { Events } from '../../Events.tsx';

// RunDrawer holds what the run produced, under the tree: the side effects it
// had and the files it wrote, one tab at a time. It can be hidden to give the
// tree more room.
export default function RunDrawer({
  ledger,
  files,
  tasks,
  runId,
  events,
  onSelectTask,
}) {
  const [tab, setTab] = useState('effects');
  const [open, setOpen] = useState(true);
  const filePaths = new Set();
  const tabs = [
    { id: 'effects', label: 'Side effects', count: ledger.effects?.length },
    { id: 'files', label: 'Files', count: files.length },
    { id: 'receipts', label: 'Receipts' },
    { id: 'events', label: 'Events' },
  ];

  const show = (id) => {
    setTab(id);
    setOpen(true);
  };

  return (
    <section className="drawer" aria-label="What the run produced">
      <div className="drawer-head">
        <div className="tabs" role="tablist">
          {tabs.map(({ id, label, count }) => (
            <button
              key={id}
              type="button"
              role="tab"
              id={`tab-${id}`}
              aria-controls="drawer-panel"
              aria-selected={open && tab === id}
              className="tab"
              onClick={() => show(id)}
            >
              {label}
              {count !== undefined && (
                <span className="tab-count">{count}</span>
              )}
            </button>
          ))}
        </div>
        <button
          type="button"
          className="drawer-toggle"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? 'Hide' : 'Show'}
        </button>
      </div>
      {open && (
        <div
          className="drawer-body"
          role="tabpanel"
          id="drawer-panel"
          aria-labelledby={`tab-${tab}`}
        >
          {tab === 'effects' ? (
            <EffectsPanel
              {...ledger}
              tasks={tasks}
              filePaths={filePaths}
              onSelectTask={onSelectTask}
            />
          ) : tab === 'receipts' ? (
            <Receipts id={runId} />
          ) : tab === 'events' ? (
            <Events items={events} />
          ) : (
            <div className="files">
              <p className="muted">File paths from recorded writes.</p>
              {files.length ? (
                <ul>
                  {files.map((path) => (
                    <li key={path}>
                      <code>{path}</code>
                    </li>
                  ))}
                </ul>
              ) : (
                <p>No recorded writes.</p>
              )}
            </div>
          )}
        </div>
      )}
    </section>
  );
}
