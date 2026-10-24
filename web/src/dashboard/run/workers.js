// Numbered workers cycle through the active theme. Other IDs hash to a stable slot.
const PALETTE = [
  'working',
  'in-review',
  'ready',
  'merged',
  'validating',
  'needs-you',
].map((name) => 'var(--color-status-' + name + ')');

export function workerColor(workerId) {
  if (!workerId) return null;
  const numbered = /(\d+)$/.exec(workerId);
  const slot = numbered ? Number(numbered[1]) - 1 : hash(workerId);
  return PALETTE[((slot % PALETTE.length) + PALETTE.length) % PALETTE.length];
}

function hash(text) {
  let value = 0;
  for (const char of text) value = (value * 31 + char.charCodeAt(0)) | 0;
  return value;
}
