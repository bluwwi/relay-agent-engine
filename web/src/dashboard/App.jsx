import { useEffect, useState } from 'react';
import { PanelLeft, Plus, ChevronRight, Server } from 'lucide-react';
import { useFeed } from '../useFeed';
import { useCluster } from './cluster/useCluster';
import Workers from './cluster/Workers';
import Appearance from './theme/Appearance';
import Sidebar from './components/Sidebar';
import Dialog from './components/Dialog';
import NewRun from './components/NewRun';
import RunList from './components/RunList';
import Board from './components/Board';
import RunView from './components/RunView';

export default function App() {
  const [hash, navigate] = useState(location.hash);
  const [dialog, open] = useState('');
  const [query, setQuery] = useState('');
  const [collapsed, collapse] = useState(
    () => localStorage.getItem('relay.sidebar') === 'closed',
  );
  const [mobile, showMobile] = useState(false);
  const [revision, refresh] = useState(0);
  const { data: runs = [], error } = useFeed('/runs', revision);
  const cluster = useCluster();
  const online = cluster.cluster?.workers?.filter((w) => w.alive).length ?? 0;
  const runId = /^#\/runs\/([0-9a-f-]+)$/i.exec(hash)?.[1];
  const page = runId ? 'detail' : hash === '#/workers' ? 'workers' : 'runs';
  function dismiss() {
    open('');
    showMobile(false);
  }
  function toggle() {
    if (matchMedia('(max-width: 800px)').matches) showMobile((s) => !s);
    else {
      localStorage.setItem('relay.sidebar', collapsed ? 'open' : 'closed');
      collapse(!collapsed);
    }
  }
  useEffect(() => {
    function change() {
      navigate(location.hash);
      dismiss();
    }
    function shortcut(e) {
      if (
        (e.ctrlKey || e.metaKey) &&
        e.key.toLowerCase() === 'k' &&
        !document.querySelector('dialog[open]')
      ) {
        e.preventDefault();
        open('Search runs');
      }
      if (e.key === 'Escape') showMobile(false);
    }
    window.addEventListener('hashchange', change);
    window.addEventListener('keydown', shortcut);
    return () => {
      window.removeEventListener('hashchange', change);
      window.removeEventListener('keydown', shortcut);
    };
  }, []);
  function created(id) {
    refresh((n) => n + 1);
    setQuery('');
    dismiss();
    location.hash = '/runs/' + id;
  }
  return (
    <div
      className={
        'workspace' +
        (collapsed ? ' collapsed' : '') +
        (mobile ? ' mobile-open' : '')
      }
    >
      {mobile && (
        <button
          className="scrim"
          aria-label="Dismiss navigation"
          onClick={dismiss}
        />
      )}
      <Sidebar
        runs={runs}
        page={page}
        runId={runId}
        online={online}
        open={open}
        close={dismiss}
        toggle={toggle}
      />
      <main className="main">
        <header className="titlebar">
          <button
            className="icon-button expand"
            onClick={toggle}
            aria-label="Open sidebar"
          >
            <PanelLeft />
          </button>
          {runId ? (
            <>
              <a href="#/">Runs</a>
              <ChevronRight />
              <code>{runId.slice(0, 8)}</code>
            </>
          ) : (
            <h1>{page === 'workers' ? 'Workers' : 'Runs'}</h1>
          )}
          <div className="actions">
            {page !== 'workers' && (
              <a className="quiet online" href="#/workers">
                <Server />
                {cluster.error
                  ? 'Offline'
                  : cluster.cluster
                    ? online + ' online'
                    : 'Connecting…'}
              </a>
            )}
            <button className="primary" onClick={() => open('New run')}>
              <Plus />
              New run
            </button>
          </div>
        </header>
        {page === 'detail' ? (
          <RunView key={runId} runId={runId} cluster={cluster} />
        ) : page === 'workers' ? (
          <Workers {...cluster} />
        ) : (
          <>
            {error && <p role="alert">{error}</p>}
            <Board runs={runs} query={query} setQuery={setQuery} />
          </>
        )}
      </main>
      {dialog && (
        <Dialog title={dialog} onDismiss={dismiss}>
          {dialog === 'New run' ? (
            <NewRun onCreated={created} />
          ) : dialog === 'Appearance' ? (
            <Appearance />
          ) : (
            <RunList runs={runs} selectedId={runId} search onSelect={dismiss} />
          )}
        </Dialog>
      )}
    </div>
  );
}
