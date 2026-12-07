// Shape of GET /healthz — must match healthBody in backend/internal/platform/httpserver/router.go.
export type Health = {
  status: 'ok' | 'degraded'
  db: 'ok' | 'error'
}

export async function fetchHealth(): Promise<Health> {
  const res = await fetch('/healthz')
  // 503 still carries a JSON body ({"status":"degraded",...}), so parse it either way.
  return (await res.json()) as Health
}
