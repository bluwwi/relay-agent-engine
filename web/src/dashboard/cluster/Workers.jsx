import { Server, RefreshCw } from 'lucide-react';
import { ago } from '../format';
import { workerColor } from '../run/workers';

export default function Workers({ cluster, error, refresh }) {
  const workers = cluster?.workers ?? [];
  return (
    <section className="workers-page">
      <div className="toolbar">
        <span>{workers.filter((w) => w.alive).length} online</span>
        <button className="quiet" onClick={refresh}>
          <RefreshCw />
          Refresh
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
      <div className="table-scroll">
        <table>
          <thead>
            <tr>
              {[
                'Worker',
                'Status',
                'Model tiers',
                'In flight',
                'Last heartbeat',
              ].map((label) => (
                <th key={label}>{label}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {workers.map((w) => (
              <tr key={w.id}>
                <td>
                  <div>
                    <Server style={{ color: workerColor(w.id) }} />
                    {w.id}
                  </div>
                </td>
                <td data-status={w.alive ? 'completed' : 'offline'}>
                  <div>
                    <i className="swatch-dot" />
                    {w.alive ? 'Online' : 'Offline'}
                  </div>
                </td>
                <td>{w.tiers.join(', ')}</td>
                <td>{w.alive ? w.in_flight : '—'}</td>
                <td title={new Date(w.last_heartbeat).toLocaleString()}>
                  {ago(w.last_heartbeat)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!workers.length && !error && (
        <p className="muted">
          {cluster ? 'No workers registered' : 'Reading workers…'}
        </p>
      )}
    </section>
  );
}
