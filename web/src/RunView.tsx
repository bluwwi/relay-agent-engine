import { useState } from 'react'
import { useFeed } from './useFeed'
import { request } from './api'
import type { Inspection } from './types'
import { Badge, ErrorLine } from './Status'
import { TaskTree } from './TaskTree'
import { Events } from './Events'
import { Effects } from './Effects'
import { Receipts } from './Receipts'
export function RunView({ id }: { id: string }) {
  const [tab, setTab] = useState('Tasks')
  const [revision, refresh] = useState(0)
  const { data, error } = useFeed<Inspection>(
    '/runs/' + id + '/inspection',
    revision,
  )
  const [action, setAction] = useState('')
  const [busy, setBusy] = useState(false)
  const root = data?.tasks.find((t) => !t.parent_id)
  async function replay() {
    if (!root) return
    setBusy(true)
    try {
      await request('/tasks/' + root.id + '/replay', { method: 'POST' })
      setAction('Replay accepted')
      refresh((n) => n + 1)
    } catch (e) {
      setAction(String(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="panel inspector">
      <header>
        <h2>Run inspector</h2>
        {data && <Badge value={data.status} />}
      </header>
      <ErrorLine text={error} />
      <code>{id}</code>
      {data ? (
        <>
          <h3>{data.goal}</h3>
          <div className="facts">
            <span>{data.tasks.length} tasks</span>
            <span>{data.tokens.toLocaleString()} tokens used</span>
          </div>
          {root?.result && (
            <section className="result">
              <h4>Root result</h4>
              <pre>{root.result}</pre>
            </section>
          )}
          {root?.error && <p className="error">{root.error}</p>}
          {root?.status === 'dead' && (
            <button disabled={busy} onClick={replay}>
              Replay root task
            </button>
          )}
          {action && <p role="status">{action}</p>}
          <nav aria-label="Inspector views">
            {['Tasks', 'Events', 'Tool effects', 'Receipts'].map((name) => (
              <button
                key={name}
                aria-pressed={name === tab}
                onClick={() => setTab(name)}
              >
                {name}
              </button>
            ))}
          </nav>
          {tab === 'Tasks' && <TaskTree tasks={data.tasks} />}
          {tab === 'Events' && <Events items={data.events} />}
          {tab === 'Tool effects' && <Effects items={data.effects} />}
          {tab === 'Receipts' && <Receipts id={id} />}
        </>
      ) : (
        !error && <p>Loading run…</p>
      )}
    </section>
  )
}
