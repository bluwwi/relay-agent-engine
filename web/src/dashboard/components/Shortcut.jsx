// Adapted for Relay from OrchestratorInc/agent-orchestrator, Apache-2.0. See public/licenses.
export default function Shortcut({ keys }) {
  return (
    <span className="shortcuts" aria-hidden="true">
      {keys.map((key) => (
        <kbd key={key}>{key}</kbd>
      ))}
    </span>
  );
}
