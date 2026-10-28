import { AccessDenied, readSession } from '../tenants/readSession';
import { uuid } from '../approvals/api';
export type Limit = {
  mode: 'UNSPECIFIED' | 'CAPPED' | 'UNLIMITED';
  value: string | null;
};
export type Draft = {
  code: string;
  name: string;
  description: string;
  period: { unit: 'DAYS' | 'MONTHS'; count: number } | null;
  price_rupiah: string | null;
  entitlements: {
    features: { code: string; available: boolean }[];
    users: Limit;
    devices: Limit;
    usage: {
      code: string;
      unit: 'GRAM' | 'BYTE' | 'OPERATION';
      window: 'PER_PERIOD' | 'LIFETIME';
      limit: Limit;
    }[];
  };
};
export type Version = {
  plan_id: string;
  version: string;
  operation_id: string;
  principal_id: string;
  status: 'DRAFT' | 'PUBLISHED';
  publication?: { operation_id: string; recorded_at: string };
  draft: Draft;
  snapshot_digest: string;
  reason: string;
  recorded_at: string;
};
export type Page = {
  plans: Version[];
  next_cursor?: string;
  observed_at: string;
  access_expires_at: string;
  publication_enabled: false;
};
export type Intent = {
  plan_id: string;
  operation_id: string;
  expected_version: string;
  reason: string;
  draft: Draft;
};
export type Receipt = Version & {
  grant_id: string;
  request_digest: string;
  publication_enabled: false;
};
export const validPlanToken = (s: string) => /^lame_plan_[0-9a-f]{64}$/.test(s);
export function decimal(v: unknown): v is string {
  return (
    typeof v === 'string' &&
    /^(0|[1-9][0-9]{0,18})$/.test(v) &&
    BigInt(v) <= 9223372036854775807n
  );
}
const obj = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === 'object';
const code = (v: unknown): v is string =>
  typeof v === 'string' && /^[a-z][a-z0-9_]{0,63}$/.test(v);
const date = (v: unknown): v is string =>
  typeof v === 'string' && Number.isFinite(Date.parse(v));
const hash = (v: unknown): v is string =>
  typeof v === 'string' && /^[0-9a-f]{64}$/.test(v);
export const priceLabel = (price: string | null) =>
  price === null
    ? 'Belum ditetapkan'
    : `Rp${new Intl.NumberFormat('id-ID').format(BigInt(price))}`;
export function limitLabel(l: Limit) {
  return l.mode === 'UNSPECIFIED'
    ? 'Belum ditetapkan'
    : l.mode === 'UNLIMITED'
      ? 'Tanpa batas'
      : new Intl.NumberFormat('id-ID').format(BigInt(l.value!));
}
export class PlanError extends Error {
  constructor(public code: string) {
    super(code);
  }
}
export async function planFetch(
  token: string,
  path: string,
  signal: AbortSignal,
  body?: string,
): Promise<unknown> {
  if (!validPlanToken(token)) throw new AccessDenied();
  const r = await fetch(path, {
    signal,
    method: body === undefined ? 'GET' : 'POST',
    cache: 'no-store',
    credentials: 'omit',
    redirect: 'error',
    headers: {
      Authorization: `Bearer ${token}`,
      Accept: 'application/json',
      ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
    },
    body,
  });
  if (r.status === 401 || r.status === 403) throw new AccessDenied();
  const raw: unknown = await r.json().catch(() => undefined);
  if (!r.ok) {
    const safe = [
      'INVALID_REQUEST',
      'PLAN_NOT_FOUND',
      'PLAN_OPERATION_CONFLICT',
      'PLAN_VERSION_STALE',
      'PLAN_CONFLICT',
    ];
    throw new PlanError(
      obj(raw) && typeof raw.code === 'string' && safe.includes(raw.code)
        ? raw.code
        : 'PLAN_UNAVAILABLE',
    );
  }
  return raw;
}
export function parseLimit(v: unknown): Limit {
  if (
    !obj(v) ||
    !['UNSPECIFIED', 'CAPPED', 'UNLIMITED'].includes(String(v.mode)) ||
    (v.mode === 'CAPPED' ? !decimal(v.value) : v.value !== null)
  )
    throw new Error('INVALID_LIMIT');
  return { mode: v.mode as Limit['mode'], value: v.value as string | null };
}
export function parseDraft(v: unknown): Draft {
  if (
    !obj(v) ||
    !code(v.code) ||
    typeof v.name !== 'string' ||
    !v.name.trim() ||
    new TextEncoder().encode(v.name).length > 120 ||
    typeof v.description !== 'string' ||
    new TextEncoder().encode(v.description).length > 2000 ||
    (v.price_rupiah !== null && !decimal(v.price_rupiah)) ||
    !obj(v.entitlements)
  )
    throw new Error('INVALID_DRAFT');
  let period: Draft['period'] = null;
  if (v.period !== null) {
    if (
      !obj(v.period) ||
      !['DAYS', 'MONTHS'].includes(String(v.period.unit)) ||
      !Number.isSafeInteger(v.period.count) ||
      Number(v.period.count) < 1 ||
      Number(v.period.count) > 2147483647
    )
      throw new Error('INVALID_PERIOD');
    period = {
      unit: v.period.unit as 'DAYS' | 'MONTHS',
      count: Number(v.period.count),
    };
  }
  const e = v.entitlements;
  if (
    !Array.isArray(e.features) ||
    !Array.isArray(e.usage) ||
    e.features.length > 64 ||
    e.usage.length > 64
  )
    throw new Error('INVALID_ENTITLEMENTS');
  const features = e.features.map((f: unknown) => {
    if (!obj(f) || !code(f.code) || typeof f.available !== 'boolean')
      throw new Error('INVALID_FEATURE');
    return { code: f.code, available: f.available };
  });
  const usage = e.usage.map((u: unknown) => {
    if (
      !obj(u) ||
      !code(u.code) ||
      !['GRAM', 'BYTE', 'OPERATION'].includes(String(u.unit)) ||
      !['PER_PERIOD', 'LIFETIME'].includes(String(u.window))
    )
      throw new Error('INVALID_USAGE');
    return {
      code: u.code,
      unit: u.unit as Draft['entitlements']['usage'][number]['unit'],
      window: u.window as 'PER_PERIOD' | 'LIFETIME',
      limit: parseLimit(u.limit),
    };
  });
  if (
    new Set(features.map((f) => f.code)).size !== features.length ||
    new Set(usage.map((u) => u.code)).size !== usage.length
  )
    throw new Error('DUPLICATE_ENTITLEMENT');
  return {
    code: v.code,
    name: v.name,
    description: v.description,
    period,
    price_rupiah: v.price_rupiah as string | null,
    entitlements: {
      features,
      users: parseLimit(e.users),
      devices: parseLimit(e.devices),
      usage,
    },
  };
}
export function parseVersion(v: unknown): Version {
  if (
    !obj(v) ||
    !uuid(v.plan_id) ||
    !uuid(v.operation_id) ||
    !uuid(v.principal_id) ||
    !decimal(v.version) ||
    v.version === '0' ||
    (v.status !== 'DRAFT' && v.status !== 'PUBLISHED') ||
    !hash(v.snapshot_digest) ||
    typeof v.reason !== 'string' ||
    !date(v.recorded_at)
  )
    throw new Error('INVALID_VERSION');
  let publication: Version['publication'];
  if (v.status === 'PUBLISHED') {
    if (
      !obj(v.publication) ||
      !uuid(v.publication.operation_id) ||
      !date(v.publication.recorded_at)
    )
      throw new Error('INVALID_PUBLICATION');
    publication = {
      operation_id: v.publication.operation_id,
      recorded_at: v.publication.recorded_at,
    };
  } else if (v.publication !== undefined)
    throw new Error('INVALID_PUBLICATION');
  return {
    plan_id: v.plan_id,
    version: v.version,
    operation_id: v.operation_id,
    principal_id: v.principal_id,
    status: v.status,
    ...(publication ? { publication } : {}),
    draft: parseDraft(v.draft),
    snapshot_digest: v.snapshot_digest,
    reason: v.reason,
    recorded_at: v.recorded_at,
  };
}
export function parsePage(v: unknown, id?: string): Page {
  if (
    !obj(v) ||
    !Array.isArray(v.plans) ||
    v.plans.length > 25 ||
    v.publication_enabled !== false ||
    !date(v.observed_at) ||
    !date(v.access_expires_at) ||
    Date.parse(v.access_expires_at) <= Date.parse(v.observed_at) ||
    (v.next_cursor !== undefined &&
      (typeof v.next_cursor !== 'string' ||
        !v.next_cursor ||
        v.next_cursor.length > 1024))
  )
    throw new Error('INVALID_PAGE');
  const plans = v.plans.map(parseVersion);
  if (
    plans.some((p) => id && p.plan_id !== id) ||
    new Set(plans.map((p) => p.operation_id)).size !== plans.length
  )
    throw new Error('INVALID_PAGE');
  return {
    plans,
    observed_at: v.observed_at,
    access_expires_at: v.access_expires_at,
    next_cursor: v.next_cursor as string | undefined,
    publication_enabled: false,
  };
}
export function planSession(token: string, id?: string, history = false) {
  return readSession<Page, [cursor?: string, search?: string, status?: string]>(
    async (signal, cursor = '', search = '', status = '') => {
      if (id && !uuid(id)) throw new Error('INVALID_ID');
      const q = new URLSearchParams();
      if (!id || history) {
        q.set('limit', '25');
        if (cursor) q.set('cursor', cursor);
      }
      if (!id) {
        if (search) q.set('q', search);
        if (status) q.set('status', status);
      }
      const page = parsePage(
        await planFetch(
          token,
          `/api/v1/platform/plans${id ? `/${id}${history ? '/versions' : ''}` : ''}${q.size ? '?' + q : ''}`,
          signal,
        ),
        id,
      );
      if (id && !history && page.plans.length !== 1)
        throw new Error('INVALID_DETAIL');
      if (cursor && page.next_cursor === cursor)
        throw new Error('INVALID_CURSOR');
      return page;
    },
  );
}
