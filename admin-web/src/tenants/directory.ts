export const lifecycleLabels = {
  UNSET: 'Belum ditetapkan',
  ACTIVE: 'Aktif',
  SUSPENDED: 'Ditangguhkan',
  CLOSED: 'Ditutup',
} as const;
export type LifecycleStatus = keyof typeof lifecycleLabels;
export type LifecycleFilter = LifecycleStatus | '';
export const isLifecycleStatus = (v: unknown): v is LifecycleStatus =>
  typeof v === 'string' && Object.hasOwn(lifecycleLabels, v);
export type Lifecycle = {
  status: LifecycleStatus;
  revision: number;
  recorded_at: string;
  origin: 'MIGRATION_000016' | 'BUSINESS_CREATED';
};
export type Tenant = {
  id: string;
  name: string;
  timezone: string;
  created_at: string;
  lifecycle: Lifecycle;
};
export type Page = {
  tenants: Tenant[];
  next_cursor?: string;
  observed_at: string;
  access_expires_at: string;
};
export type State = {
  kind: 'idle' | 'loading' | 'ready' | 'error' | 'denied';
  page?: Page;
};
export class AccessDenied extends Error {}
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
export const validCredential = (token: string) =>
  /^lame_platform_[0-9a-f]{64}$/.test(token);
const object = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === 'object';
const date = (v: unknown): v is string =>
  typeof v === 'string' && Number.isFinite(Date.parse(v));

export async function loadDirectory(
  token: string,
  search: string,
  cursor: string,
  signal: AbortSignal,
  status: LifecycleFilter = '',
): Promise<Page> {
  if (!validCredential(token)) throw new AccessDenied();
  const query = new URLSearchParams({ q: search, limit: '25' });
  if (status) {
    if (!isLifecycleStatus(status)) throw new Error('INVALID_FILTER');
    query.set('status', status);
  }
  if (cursor) query.set('cursor', cursor);
  const response = await fetch(`/api/v1/platform/tenants?${query}`, {
    signal,
    cache: 'no-store',
    credentials: 'omit',
    redirect: 'error',
    headers: { Authorization: `Bearer ${token}`, Accept: 'application/json' },
  });
  if (response.status === 401 || response.status === 403)
    throw new AccessDenied();
  if (!response.ok) throw new Error('DIRECTORY_UNAVAILABLE');
  const raw: unknown = await response.json();
  if (
    !object(raw) ||
    !Array.isArray(raw.tenants) ||
    raw.tenants.length > 25 ||
    !date(raw.observed_at) ||
    !date(raw.access_expires_at) ||
    Date.parse(raw.access_expires_at) <= Date.parse(raw.observed_at) ||
    (raw.next_cursor !== undefined &&
      (typeof raw.next_cursor !== 'string' || raw.next_cursor.length > 512))
  )
    throw new Error('INVALID_RESPONSE');
  const tenants = raw.tenants.map((t: unknown): Tenant => {
    if (
      !object(t) ||
      typeof t.id !== 'string' ||
      !uuid.test(t.id) ||
      typeof t.name !== 'string' ||
      typeof t.timezone !== 'string' ||
      !date(t.created_at) ||
      !object(t.lifecycle) ||
      !isLifecycleStatus(t.lifecycle.status) ||
      t.lifecycle.revision !== 1 ||
      !date(t.lifecycle.recorded_at) ||
      (t.lifecycle.origin !== 'MIGRATION_000016' &&
        t.lifecycle.origin !== 'BUSINESS_CREATED')
    )
      throw new Error('INVALID_RESPONSE');
    return {
      id: t.id,
      name: t.name,
      timezone: t.timezone,
      created_at: t.created_at,
      lifecycle: {
        status: t.lifecycle.status,
        revision: t.lifecycle.revision,
        recorded_at: t.lifecycle.recorded_at,
        origin: t.lifecycle.origin,
      },
    };
  });
  if (new Set(tenants.map((t) => t.id)).size !== tenants.length)
    throw new Error('INVALID_RESPONSE');
  return {
    tenants,
    observed_at: raw.observed_at,
    access_expires_at: raw.access_expires_at,
    next_cursor: raw.next_cursor as string | undefined,
  };
}

// Memory-only state: late responses cannot restore a cleared session. No bearer
// or directory data is persisted or stored in TanStack query keys.
export function directorySession(token: string, loader = loadDirectory) {
  let state: State = { kind: 'idle' };
  let generation = 0;
  let controller: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const listeners = new Set<() => void>();
  const emit = (next: State) => {
    state = next;
    listeners.forEach((fn) => fn());
  };
  const clear = () => {
    generation++;
    controller?.abort();
    clearTimeout(timer);
    emit({ kind: 'idle' });
  };
  return {
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => {
        listeners.delete(fn);
      };
    },
    snapshot: () => state,
    clear,
    async load(search: string, cursor: string, status: LifecycleFilter = '') {
      clear();
      const current = generation;
      controller = new AbortController();
      emit({ kind: 'loading' });
      const started = performance.now();
      try {
        const page = await loader(
          token,
          search,
          cursor,
          controller.signal,
          status,
        );
        if (current !== generation) return;
        const ttl =
          Math.min(
            Date.parse(page.access_expires_at) - Date.parse(page.observed_at),
            8 * 60 * 60 * 1000,
          ) -
          (performance.now() - started);
        // Subtract the whole request duration conservatively, without trusting
        // the workstation's wall clock or briefly exposing an expired response.
        if (ttl <= 0) {
          emit({ kind: 'denied' });
          return;
        }
        emit({ kind: 'ready', page });
        timer = setTimeout(
          () => {
            generation++;
            controller?.abort();
            emit({ kind: 'denied' });
          },
          Math.max(0, ttl),
        );
      } catch (error) {
        if (current !== generation) return;
        emit({ kind: error instanceof AccessDenied ? 'denied' : 'error' });
      }
    },
  };
}
