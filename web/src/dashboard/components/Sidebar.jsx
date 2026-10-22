import {
  Columns3,
  PanelLeft,
  Palette,
  Search,
  Server,
  ChevronDown,
  Plus,
  Workflow,
} from 'lucide-react';
import RunList from './RunList';
import Shortcut from './Shortcut';

export default function Sidebar({
  runs,
  runId,
  page,
  online,
  open,
  close,
  toggle,
}) {
  return (
    <aside className="sidebar">
      <div className="brand">
        <Workflow />
        <strong>Relay</strong>
        <button
          className="icon-button"
          title="Collapse sidebar"
          aria-label="Collapse sidebar"
          onClick={toggle}
        >
          <PanelLeft />
        </button>
      </div>
      <div className="links">
        <button onClick={() => open('Search runs')}>
          <Search />
          Search
          <Shortcut
            keys={[navigator.platform.includes('Mac') ? '⌘' : 'Ctrl', 'K']}
          />
        </button>
        <a
          href="#/"
          onClick={close}
          aria-current={page === 'runs' ? 'page' : undefined}
        >
          <Columns3 />
          Runs<span>{runs.length}</span>
        </a>
        <a
          href="#/workers"
          onClick={close}
          aria-current={page === 'workers' ? 'page' : undefined}
        >
          <Server />
          Workers<span>{online}</span>
        </a>
      </div>
      <details className="history" open>
        <summary>
          <ChevronDown />
          Recent runs
        </summary>
        <button
          aria-label="New run"
          className="icon-button"
          title="New run"
          onClick={() => open('New run')}
        >
          <Plus />
        </button>
        <RunList runs={runs} selectedId={runId} onSelect={close} />
      </details>
      <button className="appearance" onClick={() => open('Appearance')}>
        <Palette />
        Appearance
      </button>
    </aside>
  );
}
