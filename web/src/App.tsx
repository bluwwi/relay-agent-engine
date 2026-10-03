import { useState, useEffect } from 'react'
import { Cluster } from './Cluster'
import { RunView } from './RunView'
import { NewRun } from './NewRun'
import { History } from './History'
function selected() {
  return /^#\/runs\/([0-9a-f-]{36})$/i.exec(location.hash)?.[1] ?? ''
}
export default function App() {
  const [id, setId] = useState(selected)
  const [revision, refresh] = useState(0)
  useEffect(() => {
    const change = () => setId(selected())
    window.addEventListener('hashchange', change)
    return () => window.removeEventListener('hashchange', change)
  }, [])
  return (
    <>
      <div className="top">
        <strong>Relay</strong>
        <span>Testing console</span>
      </div>
      <main>
        <aside>
          <NewRun
            onCreated={(key) => {
              location.hash = '/runs/' + key
              refresh((n) => n + 1)
            }}
          />
          <History id={id} revision={revision} />
        </aside>
        <div className="content">
          <Cluster />
          {id ? (
            <RunView key={id} id={id} />
          ) : (
            <section className="panel">
              <h2>Run inspector</h2>
              <p>
                Select a recent run or submit a goal to inspect its execution.
              </p>
            </section>
          )}
        </div>
      </main>
    </>
  )
}
