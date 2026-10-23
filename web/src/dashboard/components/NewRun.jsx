import { useState } from 'react';
import { ArrowUp } from 'lucide-react';
import { createRun } from '../api.js';
import Shortcut from './Shortcut';

export default function NewRun({ onCreated }) {
  const [goal, setGoal] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function submit(event) {
    event.preventDefault();
    if (!goal.trim() || busy) return;
    setBusy(true);
    setError('');
    try {
      onCreated(await createRun(goal.trim()));
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <form className="composer" onSubmit={submit}>
      <textarea
        id="goal"
        aria-label="Goal"
        rows={5}
        value={goal}
        disabled={busy}
        placeholder="What should the agent do?"
        onChange={(e) => setGoal(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) submit(e);
        }}
      />
      {error && <p role="alert">{error}</p>}
      <footer>
        <Shortcut
          keys={[navigator.platform.includes('Mac') ? '⌘' : 'Ctrl', 'Enter']}
        />
        <button
          className="primary"
          disabled={busy || !goal.trim()}
          type="submit"
        >
          {busy ? 'Starting…' : 'Start run'}
          <ArrowUp />
        </button>
      </footer>
    </form>
  );
}
