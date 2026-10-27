import { validCredential, type Lifecycle } from './directory';
import { AccessDenied, readSession } from './readSession';

export type HistoryPage = {
  business_id: string;
  events: Lifecycle[];
  observed_at: string;
  access_expires_at: string;
  next_cursor?: string;
};
const object = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === 'object';
const date = (v: unknown): v is string =>
  typeof v === 'string' && Number.isFinite(Date.parse(v));

export async function loadHistory(
  token: string,
  businessId: string,
  cursor: string,
  signal: AbortSignal,
): Promise<HistoryPage> {
  if (!validCredential(token)) throw new AccessDenied();
  if (
    !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(
      businessId,
    )
  )
    throw new Error('INVALID_TENANT');
  const query = new URLSearchParams({ limit: '25' });
  if (cursor) query.set('cursor', cursor);
  const response = await fetch(
    `/api/v1/platform/tenants/${businessId}/lifecycle-history?${query}`,
    {
      signal,
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
    },
  );
  if (response.status === 401 || response.status === 403)
    throw new AccessDenied();
  if (!response.ok) throw new Error('LIFECYCLE_HISTORY_UNAVAILABLE');
  const raw: unknown = await response.json();
  if (
    !object(raw) ||
    raw.business_id !== businessId ||
    !Array.isArray(raw.events) ||
    raw.events.length > 25 ||
    !date(raw.observed_at) ||
    !date(raw.access_expires_at) ||
    Date.parse(raw.access_expires_at) <= Date.parse(raw.observed_at) ||
    (raw.next_cursor !== undefined &&
      (typeof raw.next_cursor !== 'string' ||
        raw.next_cursor.length === 0 ||
        raw.next_cursor.length > 512 ||
        raw.next_cursor === cursor)) ||
    (raw.events.length === 0 && (!cursor || raw.next_cursor !== undefined))
  )
    throw new Error('INVALID_RESPONSE');
  // The accepted database contract is still baseline-only. Unknown transitions
  // must fail closed until schema, policy and client contract are approved together.
  const events = raw.events.map((e: unknown): Lifecycle => {
    if (
      !object(e) ||
      e.status !== 'UNSET' ||
      e.revision !== 1 ||
      !date(e.recorded_at) ||
      (e.origin !== 'MIGRATION_000016' && e.origin !== 'BUSINESS_CREATED')
    )
      throw new Error('INVALID_RESPONSE');
    return {
      status: e.status,
      revision: e.revision,
      recorded_at: e.recorded_at,
      origin: e.origin,
    };
  });
  if (new Set(events.map((e) => e.revision)).size !== events.length)
    throw new Error('INVALID_RESPONSE');
  return {
    business_id: businessId,
    events,
    observed_at: raw.observed_at,
    access_expires_at: raw.access_expires_at,
    next_cursor: raw.next_cursor as string | undefined,
  };
}

export function historySession(
  token: string,
  businessId: string,
  loader = loadHistory,
) {
  return readSession<HistoryPage, [cursor: string]>((signal, cursor) =>
    loader(token, businessId, cursor, signal),
  );
}
