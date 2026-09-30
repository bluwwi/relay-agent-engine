import type { Inspection } from './types'
import { clock } from './time'
export function Effects({ items }: { items: Inspection['effects'] }) {
  return (
    <>
      {items.map((e, i) => (
        <details key={e.task_id + e.step_seq + i}>
          <summary>
            <b>{e.tool_name}</b>
            <small>
              {e.result === null ? 'Claimed' : 'Result saved'} ·{' '}
              {clock(e.claimed_at)}
            </small>
          </summary>
          <code>
            {e.task_id} · step {e.step_seq}
          </code>
          <pre>{JSON.stringify(e.result, null, 2)}</pre>
        </details>
      ))}
      {!items.length && <p>No tool calls recorded.</p>}
    </>
  )
}
