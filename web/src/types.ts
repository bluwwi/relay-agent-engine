export type Run = {
  id: string
  goal: string
  status: string
  submitted_at: string
}
export type Task = {
  id: string
  parent_id: string | null
  status: string
  prompt: string
  attempt: number
  model_tier: string
  assigned_worker: string | null
  result: string | null
  error: string | null
}
export type Inspection = Run & {
  tokens: number
  tasks: Task[]
  events: { seq: number; type: string; created_at: string; payload: unknown }[]
  effects: {
    task_id: string
    step_seq: number
    tool_name: string
    claimed_at: string
    result: unknown
  }[]
}
export type Worker = {
  id: string
  alive: boolean
  tiers: string[]
  in_flight: number
  last_heartbeat: string
}
export type Receipt = { message: string }
