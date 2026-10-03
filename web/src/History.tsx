import { useFeed } from './useFeed'
import { Badge, ErrorLine } from './Status'
import { clock } from './time'
import type { Run } from './types'
export function History({ id, revision }: { id: string; revision: number }) {
  const runs = useFeed<Run[]>('/runs', revision)
  return (
    <section className="panel">
      <header>
        <h2>Recent runs</h2>
        <small>Latest 100</small>
      </header>
      <ErrorLine text={runs.error} />
      <div className="history">
        {runs.data?.map((r) => (
          <a
            key={r.id}
            aria-current={id === r.id ? 'page' : undefined}
            href={'#/runs/' + r.id}
          >
            <b>{r.goal}</b>
            <Badge value={r.status} />
            <small>
              {new Date(r.submitted_at).toLocaleDateString()} ·{' '}
              {clock(r.submitted_at)}
            </small>
          </a>
        ))}
      </div>
      {runs.data?.length === 0 && <p>No runs yet.</p>}
    </section>
  )
}
