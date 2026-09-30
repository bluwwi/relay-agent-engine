import type { Task } from './types'
import { Badge } from './Status'
export function TaskTree({
  tasks,
  parent = null,
}: {
  tasks: Task[]
  parent?: string | null
}) {
  return (
    <ul className="tree">
      {tasks
        .filter((t) => t.parent_id === parent)
        .map((t) => (
          <li key={t.id}>
            <details>
              <summary>
                <Badge value={t.status} />
                <b>{t.prompt}</b>
                <small>
                  {t.model_tier} · attempt {t.attempt}
                </small>
              </summary>
              <div className="detail">
                <code>{t.id}</code>
                {t.assigned_worker && <p>Worker {t.assigned_worker}</p>}
                {t.error && <p>{t.error}</p>}
                {t.result && <pre>{t.result}</pre>}
              </div>
            </details>
            {tasks.some((c) => c.parent_id === t.id) && (
              <TaskTree tasks={tasks} parent={t.id} />
            )}
          </li>
        ))}
    </ul>
  )
}
