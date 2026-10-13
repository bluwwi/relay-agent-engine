import { useState } from 'react'
import { useFeed } from './useFeed'
import { Badge, ErrorLine } from './Status'
import { clock } from './time'
import type { Run } from './types'
export function History({ id, revision }: { id: string; revision: number }) {
  const [filter, setFilter] = useState('')
  const runs = useFeed<Run[]>('/runs', revision)
  const filtered = runs.data?.filter((r) =>
    (r.goal + ' ' + r.id).toLowerCase().includes(filter.trim().toLowerCase()),
  )
  return (
    <section className="panel">
      <header>
        <h2>Recent runs</h2>
        <small>Latest 100</small>
      </header>
      <ErrorLine text={runs.error} />
      <label className="filter">
        Filter runs
        <input
          type="search"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="Goal or run ID"
        />
      </label>
      <div className="history">
        {filtered?.map((r) => (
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
      {filtered?.length === 0 && !!runs.data?.length && (
        <p>No matching runs.</p>
      )}
      {runs.data?.length === 0 && <p>No runs yet.</p>}
    </section>
  )
}
