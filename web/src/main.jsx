import React, { useState } from "react"
import { createRoot } from "react-dom/client"

function App() {
  const [goal, setGoal] = useState("")
  const [message, setMessage] = useState("")
  const [pending, setPending] = useState(false)

  async function submit(event) {
    event.preventDefault()
    setPending(true)
    try {
      const response = await fetch("/runs", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ goal }),
      })
      if (!response.ok) throw new Error(await response.text())
      const run = await response.json()
      setMessage("Created " + run.run_id)
    } catch (error) {
      setMessage(error.message)
    } finally {
      setPending(false)
    }
  }

  return (
    <form onSubmit={submit}>
      <label>Goal <input value={goal} onChange={e => setGoal(e.target.value)} /></label>
      <button disabled={pending}>Start run</button>
      <p role="status">{message}</p>
    </form>
  )
}

createRoot(document.getElementById("root")).render(<App />)
