import type { Inspection } from './types'
import { clock } from './time'
export function Events({ items }: { items: Inspection['events'] }) {
  return (
    <>
      {items.map((e) => (
        <details key={e.seq}>
          <summary>
            <code>#{e.seq}</code>
            <b>{e.type}</b>
            <small>{clock(e.created_at)}</small>
          </summary>
          <pre>{JSON.stringify(e.payload, null, 2)}</pre>
        </details>
      ))}
      {!items.length && <p>No recorded events.</p>}
    </>
  )
}
