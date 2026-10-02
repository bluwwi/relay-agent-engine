import { useState, type FormEvent } from 'react'
import { request } from './api'
import { ErrorLine } from './Status'
export function NewRun({ onCreated }: { onCreated: (id: string) => void }) {
  const [goal, setGoal] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!goal.trim() || busy) return
    setBusy(true)
    setError('')
    try {
      const run = await request<{ run_id: string }>('/runs', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ goal: goal.trim() }),
      })
      setGoal('')
      onCreated(run.run_id)
    } catch (e) {
      setError(String(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="panel">
      <h2>New run</h2>
      <form onSubmit={submit}>
        <label htmlFor="goal">Goal</label>
        <textarea
          id="goal"
          placeholder="Enter a goal for the workers"
          value={goal}
          onChange={(e) => setGoal(e.target.value)}
        />
        <button className="primary" disabled={busy || !goal.trim()}>
          {busy ? 'Submitting…' : 'Start run'}
        </button>
        <ErrorLine text={error} />
      </form>
    </section>
  )
}
