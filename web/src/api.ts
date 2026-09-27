export async function request<T>(
  path: string,
  options?: RequestInit,
): Promise<T> {
  const res = await fetch(path, options)
  if (!res.ok) throw Error((await res.text()).trim() || `HTTP ${res.status}`)
  return (res.status === 202 ? undefined : await res.json()) as T
}
