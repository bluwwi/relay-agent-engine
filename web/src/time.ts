export function clock(s: string) {
  return new Date(s).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
  })
}
