import { AccessDenied, readSession } from '../tenants/readSession';
import { uuid } from '../approvals/api';
import { decimal } from '../plans/api';
const object = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === 'object';
const date = (v: unknown): v is string =>
  typeof v === 'string' && Number.isFinite(Date.parse(v));
const code = (v: unknown): v is string =>
  typeof v === 'string' && /^[a-z][a-z0-9_]{0,63}$/.test(v);
const text = (v: unknown): v is string => typeof v === 'string' && v.length > 0;
export const validEntitlementToken = (v: string) =>
  /^lame_entitlement_[0-9a-f]{64}$/.test(v);
export type FactPeriod = {
  status: 'NOT_ASSIGNED' | 'NOT_STARTED' | 'ACTIVE' | 'EXPIRED' | 'UNKNOWN';
  operation_id?: string;
  started_at?: string;
  ends_at?: string;
};
export type Limit = {
  mode: 'UNKNOWN' | 'CAPPED' | 'UNLIMITED';
  value: string | null;
  measurement_status: 'NOT_MEASURED';
  used: null;
  remaining: null;
  exceeded: null;
};
export type Offer = {
  plan_id: string;
  version: string;
  publication_id: string;
  snapshot_digest: string;
  code: string;
  name: string;
  price_rupiah: string;
  period: { unit: 'DAYS' | 'MONTHS'; count: number };
};
export type EntitlementPreview = {
  business_id: string;
  observed_at: string;
  access_expires_at: string;
  enforcement_enabled: false;
  subscription: FactPeriod;
  trial: FactPeriod;
  invoice: {
    status: 'NOT_ISSUED' | 'UNPAID' | 'PARTIAL' | 'PAID';
    id?: string;
    reference?: string;
    subscription_id?: string;
    amount_rupiah: string | null;
    outstanding_rupiah: string | null;
  };
  payments: {
    status: 'NONE' | 'RECORDED';
    count: string;
    total_rupiah: string;
    last_recorded_at: string | null;
  };
  entitlement: {
    state: 'RESOLVED' | 'UNKNOWN';
    reason: string;
    access_decision: 'NOT_EVALUATED';
    offer?: Offer;
    features: {
      code: string;
      availability: 'INCLUDED' | 'NOT_INCLUDED' | 'UNKNOWN';
    }[];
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
function parsePeriod(v: unknown, observed: string, absent: string): FactPeriod {
  if (!object(v)) throw Error('INVALID_PERIOD');
  if (v.status === absent) {
    if (
      v.operation_id !== undefined ||
      v.started_at !== undefined ||
      v.ends_at !== undefined
    )
      throw Error('INVALID_ABSENCE');
    return v as FactPeriod;
  }
  if (
    !uuid(v.operation_id) ||
    !date(v.started_at) ||
    !date(v.ends_at) ||
    Date.parse(v.ends_at) <= Date.parse(v.started_at)
  )
    throw Error('INVALID_PERIOD');
  const status =
    Date.parse(observed) < Date.parse(v.started_at)
      ? 'UNKNOWN'
      : Date.parse(observed) >= Date.parse(v.ends_at)
        ? 'EXPIRED'
        : 'ACTIVE';
  if (v.status !== status) throw Error('INVALID_PERIOD_STATUS');
  return v as FactPeriod;
}
function parseLimit(v: unknown): Limit {
  if (
    !object(v) ||
    !['UNKNOWN', 'CAPPED', 'UNLIMITED'].includes(String(v.mode)) ||
    v.measurement_status !== 'NOT_MEASURED' ||
    v.used !== null ||
    v.remaining !== null ||
    v.exceeded !== null ||
    (v.mode === 'CAPPED' ? !decimal(v.value) : v.value !== null)
  )
    throw Error('INVALID_LIMIT');
  return v as Limit;
}
export function parseEntitlement(
  v: unknown,
  business: string,
): EntitlementPreview {
  if (
    !object(v) ||
    !uuid(business) ||
    v.business_id !== business ||
    !date(v.observed_at) ||
    !date(v.access_expires_at) ||
    v.enforcement_enabled !== false ||
    !object(v.entitlement) ||
    !object(v.invoice) ||
    !object(v.payments)
  )
    throw Error('INVALID_PREVIEW');
  const subscription = parsePeriod(
      v.subscription,
      v.observed_at,
      'NOT_ASSIGNED',
    ),
    trial = parsePeriod(v.trial, v.observed_at, 'NOT_STARTED'),
    r = v.entitlement;
  if (
    !['RESOLVED', 'UNKNOWN'].includes(String(r.state)) ||
    !text(r.reason) ||
    r.access_decision !== 'NOT_EVALUATED' ||
    !Array.isArray(r.features) ||
    !Array.isArray(r.usage) ||
    r.features.length > 64 ||
    r.usage.length > 64
  )
    throw Error('INVALID_RESOLUTION');
  const users = parseLimit(r.users),
    devices = parseLimit(r.devices);
  let offer: Offer | undefined;
  if (r.offer !== undefined) {
    const p = r.offer;
    if (
      !object(p) ||
      !uuid(p.plan_id) ||
      !uuid(p.publication_id) ||
      !decimal(p.version) ||
      p.version === '0' ||
      !code(p.code) ||
      !text(p.name) ||
      !decimal(p.price_rupiah) ||
      typeof p.snapshot_digest !== 'string' ||
      !/^[a-f0-9]{64}$/.test(p.snapshot_digest) ||
      !object(p.period) ||
      !Number.isInteger(p.period.count) ||
      Number(p.period.count) < 1 ||
      !(
        (p.period.unit === 'DAYS' && Number(p.period.count) <= 3660) ||
        (p.period.unit === 'MONTHS' && Number(p.period.count) <= 120)
      )
    )
      throw Error('INVALID_OFFER');
    offer = p as Offer;
  }
  const features = r.features.map((f: unknown) => {
    if (
      !object(f) ||
      !code(f.code) ||
      !['INCLUDED', 'NOT_INCLUDED', 'UNKNOWN'].includes(String(f.availability))
    )
      throw Error('INVALID_FEATURE');
    return f as EntitlementPreview['entitlement']['features'][number];
  });
  const usage = r.usage.map((u: unknown) => {
    if (
      !object(u) ||
      !code(u.code) ||
      !['GRAM', 'BYTE', 'OPERATION'].includes(String(u.unit)) ||
      !['PER_PERIOD', 'LIFETIME'].includes(String(u.window))
    )
      throw Error('INVALID_CAPACITY');
    return {
      ...u,
      limit: parseLimit(u.limit),
    } as EntitlementPreview['entitlement']['usage'][number];
  });
  if (
    new Set(features.map((f) => f.code)).size !== features.length ||
    new Set(usage.map((u) => u.code)).size !== usage.length
  )
    throw Error('DUPLICATE_RULE');
  if (r.state === 'RESOLVED') {
    if (
      !offer ||
      !['ACTIVE', 'EXPIRED'].includes(subscription.status) ||
      r.reason !== 'EXACT_PUBLISHED_VERSION' ||
      users.mode === 'UNKNOWN' ||
      devices.mode === 'UNKNOWN' ||
      features.length === 0 ||
      usage.some((u) => u.limit.mode === 'UNKNOWN')
    )
      throw Error('INVALID_RESOLVED');
  } else if (
    offer ||
    features.length ||
    usage.length ||
    users.mode !== 'UNKNOWN' ||
    devices.mode !== 'UNKNOWN' ||
    ![
      'NO_SUBSCRIPTION',
      'SOURCE_UNVERIFIED',
      'SUBSCRIPTION_TIME_UNKNOWN',
    ].includes(r.reason)
  )
    throw Error('UNSAFE_UNKNOWN');
  const invoice = v.invoice,
    payments = v.payments;
  if (
    !['NONE', 'RECORDED'].includes(String(payments.status)) ||
    !decimal(payments.count) ||
    !decimal(payments.total_rupiah) ||
    (payments.last_recorded_at !== null && !date(payments.last_recorded_at))
  )
    throw Error('INVALID_PAYMENTS');
  if (payments.count === '0') {
    if (
      payments.total_rupiah !== '0' ||
      payments.last_recorded_at !== null ||
      payments.status !== 'NONE'
    )
      throw Error('INVALID_NO_PAYMENT');
  } else if (
    payments.status !== 'RECORDED' ||
    payments.total_rupiah === '0' ||
    payments.last_recorded_at === null
  )
    throw Error('INVALID_PAYMENT_FACT');
  if (invoice.status === 'NOT_ISSUED') {
    if (
      invoice.id !== undefined ||
      invoice.reference !== undefined ||
      invoice.subscription_id !== undefined ||
      invoice.amount_rupiah !== null ||
      invoice.outstanding_rupiah !== null ||
      payments.count !== '0'
    )
      throw Error('INVALID_NO_INVOICE');
  } else {
    if (
      !uuid(invoice.id) ||
      invoice.reference !== `LAME-INV-${invoice.id.toUpperCase()}` ||
      invoice.subscription_id !== subscription.operation_id ||
      (!offer && r.reason !== 'SUBSCRIPTION_TIME_UNKNOWN') ||
      !decimal(invoice.amount_rupiah) ||
      (offer && invoice.amount_rupiah !== offer.price_rupiah) ||
      !decimal(invoice.outstanding_rupiah)
    )
      throw Error('INVALID_INVOICE');
    const total = BigInt(invoice.amount_rupiah),
      paid = BigInt(payments.total_rupiah),
      left = BigInt(invoice.outstanding_rupiah);
    if (
      paid > total ||
      total - paid !== left ||
      invoice.status !==
        (left === 0n ? 'PAID' : paid === 0n ? 'UNPAID' : 'PARTIAL')
    )
      throw Error('INVALID_RECONCILIATION');
  }
  return {
    ...v,
    subscription,
    trial,
    invoice,
    payments,
    entitlement: {
      state: r.state,
      reason: r.reason,
      access_decision: 'NOT_EVALUATED',
      ...(offer ? { offer } : {}),
      features,
      users,
      devices,
      usage,
    },
  } as EntitlementPreview;
}
export function entitlementSession(token: string, business: string) {
  return readSession<EntitlementPreview, []>(async (signal) => {
    if (!validEntitlementToken(token) || !uuid(business))
      throw new AccessDenied();
    const r = await fetch(
      `/api/v1/platform/tenants/${business}/entitlement-preview`,
      {
        signal,
        cache: 'no-store',
        credentials: 'omit',
        redirect: 'error',
        headers: {
          Authorization: `Bearer ${token}`,
          Accept: 'application/json',
        },
      },
    );
    if (r.status === 401 || r.status === 403) throw new AccessDenied();
    if (!r.ok) throw Error('PREVIEW_UNAVAILABLE');
    return parseEntitlement(await r.json(), business);
  });
}
