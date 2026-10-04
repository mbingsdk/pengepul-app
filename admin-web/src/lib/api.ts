export type Health = { status: 'ok' | 'unavailable' };

// Same-origin API access; Vite proxies this path only during development.
// Production must provide its own /api reverse proxy and security headers.
export async function getHealth(signal?: AbortSignal): Promise<Health> {
  const response = await fetch('/api/healthz', {
    signal,
    headers: { Accept: 'application/json' },
  });
  if (!response.ok) throw new Error('Layanan belum tersedia.');
  const body: unknown = await response.json();
  if (
    !body ||
    typeof body !== 'object' ||
    !('status' in body) ||
    body.status !== 'ok'
  ) {
    throw new Error('Respons layanan tidak dikenali.');
  }
  return { status: body.status };
}
