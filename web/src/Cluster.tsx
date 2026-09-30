import { useFeed } from './useFeed'
import type { Worker } from './types'
import { Badge, ErrorLine } from './Status'
import { clock } from './time'
export function Cluster() {
  const { data, error } = useFeed<{ workers: Worker[] | null }>('/cluster')
  return (
    <section className="panel">
      <header>
        <h2>Worker cluster</h2>
        <small>
          {data?.workers?.filter((w) => w.alive).length ?? 0} online
        </small>
      </header>
      <ErrorLine text={error} />
      <div className="workers">
        {data?.workers?.map((w) => (
          <article key={w.id}>
            <Badge value={w.alive ? 'online' : 'stale'} />
            <strong>{w.id}</strong>
            <small>
              {w.tiers.join(' / ')} · {w.in_flight} in flight
            </small>
            <small>Heartbeat {clock(w.last_heartbeat)}</small>
          </article>
        ))}
      </div>
      {!data?.workers?.length && (
        <p>{data ? 'No workers registered.' : 'Checking workers…'}</p>
      )}
    </section>
  )
}
