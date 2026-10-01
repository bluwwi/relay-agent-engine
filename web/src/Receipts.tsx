import { useFeed } from './useFeed'
import type { Receipt } from './types'
import { ErrorLine } from './Status'
export function Receipts({ id }: { id: string }) {
  const receipts = useFeed<Receipt[]>('/deliveries?run_id=' + id)
  return (
    <>
      <ErrorLine text={receipts.error} />
      {receipts.data?.map((r, i) => (
        <p key={i}>{r.message}</p>
      ))}
      {!receipts.error && !receipts.data?.length && (
        <p>
          {receipts.data
            ? 'No notifications received for this run.'
            : 'Loading receipts…'}
        </p>
      )}
    </>
  )
}
