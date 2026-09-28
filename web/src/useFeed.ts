import { useEffect, useState } from 'react'
import { request } from './api'
export function useFeed<T>(path: string, revision = 0) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState('')
  useEffect(() => {
    const ctl = new AbortController()
    let timer: number
    async function poll() {
      try {
        const value = await request<T>(path, { signal: ctl.signal })
        if (!ctl.signal.aborted) {
          setData(value)
          setError('')
        }
      } catch (e) {
        if (!ctl.signal.aborted) setError(String(e))
      } finally {
        if (!ctl.signal.aborted) timer = window.setTimeout(poll, 2200)
      }
    }
    void poll()
    return () => {
      ctl.abort()
      clearTimeout(timer)
    }
  }, [path, revision])
  return { data, error }
}
