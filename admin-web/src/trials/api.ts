import { AccessDenied, readSession } from '../tenants/readSession';
import { uuid } from '../approvals/api';
export const trialLabels = {
  NOT_STARTED: 'Belum dimulai',
  ACTIVE: 'Trial berjalan',
  EXPIRED: 'Trial berakhir',
  UNKNOWN: 'Status belum diketahui',
} as const;
export type TrialReceipt = {
  operation_id: string;
  business_id: string;
  principal_id: string;
  grant_id: string;
  kind: 'STARTED';
  duration_days: number;
  reason: string;
  request_digest: string;
  started_at: string;
  ends_at: string;
  enforcement_enabled: false;
};
export type TrialPage = {
  business_id: string;
  status: keyof typeof trialLabels;
  history: TrialReceipt[];
  observed_at: string;
  access_expires_at: string;
  enforcement_enabled: false;
};
export type TrialIntent = {
  business_id: string;
  operation_id: string;
  duration_days: number;
  reason: string;
};
export const validTrialToken = (v: string) =>
  /^lame_trial_[0-9a-f]{64}$/.test(v);
const object = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === 'object';
const date = (v: unknown): v is string =>
  typeof v === 'string' && Number.isFinite(Date.parse(v));
export class TrialError extends Error {
  constructor(public code: string) {
    super(code);
  }
}
export async function trialFetch(
  token: string,
  path: string,
  signal: AbortSignal,
  body?: string,
): Promise<unknown> {
  if (!/^lame_(?:trial|platform)_[0-9a-f]{64}$/.test(token))
    throw new AccessDenied();
  const r = await fetch(path, {
    signal,
    method: body === undefined ? 'GET' : 'POST',
    credentials: 'omit',
    redirect: 'error',
    cache: 'no-store',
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
      'TRIAL_NOT_FOUND',
      'TRIAL_OPERATION_CONFLICT',
      'TRIAL_ALREADY_STARTED',
      'TRIAL_CONFLICT',
    ];
    throw new TrialError(
      object(raw) && typeof raw.code === 'string' && safe.includes(raw.code)
        ? raw.code
        : 'TRIAL_UNAVAILABLE',
    );
  }
  return raw;
}
export function parseTrialReceipt(raw: unknown): TrialReceipt {
  if (
    !object(raw) ||
    !uuid(raw.operation_id) ||
    !uuid(raw.business_id) ||
    !uuid(raw.principal_id) ||
    !uuid(raw.grant_id) ||
    raw.kind !== 'STARTED' ||
    raw.enforcement_enabled !== false ||
    !Number.isSafeInteger(raw.duration_days) ||
    Number(raw.duration_days) < 1 ||
    Number(raw.duration_days) > 90 ||
    typeof raw.reason !== 'string' ||
    !raw.reason.trim() ||
    typeof raw.request_digest !== 'string' ||
    !/^[0-9a-f]{64}$/.test(raw.request_digest) ||
    !date(raw.started_at) ||
    !date(raw.ends_at) ||
    Date.parse(raw.ends_at) - Date.parse(raw.started_at) !==
      Number(raw.duration_days) * 86400000
  )
    throw new Error('INVALID_TRIAL');
  return {
    operation_id: raw.operation_id,
    business_id: raw.business_id,
    principal_id: raw.principal_id,
    grant_id: raw.grant_id,
    kind: 'STARTED',
    duration_days: Number(raw.duration_days),
    reason: raw.reason,
    request_digest: raw.request_digest,
    started_at: raw.started_at,
    ends_at: raw.ends_at,
    enforcement_enabled: false,
  };
}
export function parseTrialPage(raw: unknown, business: string): TrialPage {
  if (
    !object(raw) ||
    raw.business_id !== business ||
    !uuid(business) ||
    typeof raw.status !== 'string' ||
    !Object.hasOwn(trialLabels, raw.status) ||
    !Array.isArray(raw.history) ||
    raw.history.length > 1 ||
    raw.enforcement_enabled !== false ||
    !date(raw.observed_at) ||
    !date(raw.access_expires_at) ||
    Date.parse(raw.access_expires_at) <= Date.parse(raw.observed_at)
  )
    throw new Error('INVALID_TRIAL');
  const history = raw.history.map(parseTrialReceipt);
  if (history.some((r) => r.business_id !== business))
    throw new Error('INVALID_TRIAL');
  const event = history[0],
    now = Date.parse(raw.observed_at);
  const expected = !event
    ? 'NOT_STARTED'
    : now < Date.parse(event.started_at)
      ? 'UNKNOWN'
      : now >= Date.parse(event.ends_at)
        ? 'EXPIRED'
        : 'ACTIVE';
  if (raw.status !== expected) throw new Error('INVALID_TRIAL');
  return {
    business_id: business,
    status: raw.status as TrialPage['status'],
    history,
    observed_at: raw.observed_at,
    access_expires_at: raw.access_expires_at,
    enforcement_enabled: false,
  };
}
export function trialSession(token: string, business: string) {
  return readSession<TrialPage, []>(async (signal) => {
    if (!/^lame_platform_[0-9a-f]{64}$/.test(token)) throw new AccessDenied();
    if (!uuid(business)) throw new Error('INVALID_ID');
    return parseTrialPage(
      await trialFetch(
        token,
        `/api/v1/platform/tenants/${business}/trial`,
        signal,
      ),
      business,
    );
  });
}
