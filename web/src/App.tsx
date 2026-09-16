import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'

type CreatedRun = { run_id: string }

type RunStatusView = {
  id: string
  status: 'active' | 'completed' | 'failed' | string
  task_status: string
  result?: string
}

function statusTone(status: string) {
  if (status === 'completed') return 'border-emerald-200 bg-emerald-50 text-emerald-800'
  if (status === 'failed') return 'border-red-200 bg-red-50 text-red-800'
  return 'border-amber-200 bg-amber-50 text-amber-800'
}

function App() {
  const [goal, setGoal] = useState('')
  const [message, setMessage] = useState('')
  const [failed, setFailed] = useState(false)
  const [pending, setPending] = useState(false)
  const [runId, setRunId] = useState<string | null>(null)
  const [runStatus, setRunStatus] = useState<RunStatusView | null>(null)
  const [statusError, setStatusError] = useState('')

  useEffect(() => {
    if (!runId) return
    let cancelled = false
    let timer: number | undefined

    async function poll() {
      try {
        const response = await fetch(`/runs/${runId}`)
        if (!response.ok) {
          const text = (await response.text()).trim()
          throw new Error(text || `Request failed with status ${response.status}`)
        }
        const view: RunStatusView = await response.json()
        if (cancelled) return
        setRunStatus(view)
        if (view.status !== 'active') return
        timer = window.setTimeout(poll, 1000)
      } catch (cause) {
        if (cancelled) return
        setStatusError(cause instanceof Error ? cause.message : 'Unable to load run status')
      }
    }

    void poll()
    return () => {
      cancelled = true
      if (timer !== undefined) window.clearTimeout(timer)
    }
  }, [runId])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setPending(true)
    setFailed(false)
    setMessage('')
    setRunId(null)
    setRunStatus(null)
    setStatusError('')
    try {
      const response = await fetch('/runs', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ goal }),
      })
      if (!response.ok) {
        const text = (await response.text()).trim()
        throw new Error(text || `Request failed with status ${response.status}`)
      }
      const run: CreatedRun = await response.json()
      setMessage(`Created ${run.run_id}`)
      setRunId(run.run_id)
    } catch (cause) {
      setFailed(true)
      setMessage(cause instanceof Error ? cause.message : 'Something went wrong')
    } finally {
      setPending(false)
    }
  }

  return (
    <div className="min-h-svh bg-neutral-50 text-neutral-900">
      <main className="mx-auto flex w-full max-w-xl flex-col gap-6 px-6 py-16">
        <header>
          <h1 className="text-2xl font-semibold tracking-tight">Agent runs</h1>
          <p className="mt-1 text-sm text-neutral-600">
            Submit a goal to the Relay coordinator.
          </p>
        </header>

        <form
          onSubmit={submit}
          className="flex flex-col gap-4 rounded-xl border border-neutral-200 bg-white p-6 shadow-sm"
        >
          <div>
            <label
              htmlFor="goal"
              className="block text-sm font-medium text-neutral-700"
            >
              Goal
            </label>
            <input
              id="goal"
              value={goal}
              onChange={(event) => setGoal(event.target.value)}
              placeholder="write a research report"
              autoComplete="off"
              className="mt-2 w-full rounded-lg border border-neutral-300 px-3 py-2 text-sm outline-none transition focus:border-neutral-900 focus:ring-2 focus:ring-neutral-900/10"
            />
          </div>

          <button
            type="submit"
            disabled={pending}
            className="inline-flex items-center justify-center rounded-lg bg-neutral-900 px-4 py-2 text-sm font-medium text-white transition hover:bg-neutral-700 disabled:cursor-not-allowed disabled:opacity-50"
          >
            {pending ? 'Starting...' : 'Start run'}
          </button>
        </form>

        {message && (
          <p
            role="status"
            className={`rounded-lg border px-4 py-3 text-sm ${
              failed
                ? 'border-red-200 bg-red-50 text-red-700'
                : 'border-emerald-200 bg-emerald-50 text-emerald-700'
            }`}
          >
            {message}
          </p>
        )}

        {runId && (
          <section className="flex flex-col gap-4 rounded-xl border border-neutral-200 bg-white p-6 shadow-sm">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-sm font-medium text-neutral-700">Run status</h2>
                <p className="mt-1 font-mono text-xs text-neutral-500">{runId}</p>
              </div>
              <span
                className={`rounded-full border px-3 py-1 text-xs font-medium ${statusTone(runStatus?.status ?? 'active')}`}
              >
                {runStatus?.status ?? 'active'}
              </span>
            </div>

            {runStatus && (
              <p className="text-sm text-neutral-600">
                Task: <span className="font-medium text-neutral-900">{runStatus.task_status}</span>
              </p>
            )}

            {statusError && (
              <p role="alert" className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
                {statusError}
              </p>
            )}

            {runStatus?.result && (
              <div>
                <h3 className="text-sm font-medium text-neutral-700">Result</h3>
                <p className="mt-2 whitespace-pre-wrap rounded-lg bg-neutral-100 px-4 py-3 text-sm text-neutral-800">
                  {runStatus.result}
                </p>
              </div>
            )}
          </section>
        )}
      </main>
    </div>
  )
}

export default App
