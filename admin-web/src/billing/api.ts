import { AccessDenied, readSession } from '../tenants/readSession';
import { uuid } from '../approvals/api';
import { decimal } from '../plans/api';
const object = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === 'object';
const date = (v: unknown): v is string =>
  typeof v === 'string' && Number.isFinite(Date.parse(v));
const hash = (v: unknown): v is string =>
  typeof v === 'string' && /^[0-9a-f]{64}$/.test(v);
const text = (v: unknown): v is string => typeof v === 'string' && v.length > 0;
export const validBillingToken = (v: string) =>
  /^lame_billing_[0-9a-f]{64}$/.test(v);
export const statusLabel = {
  UNPAID: 'Belum dibayar',
  PARTIAL: 'Sebagian',
  PAID: 'Lunas',
};
export const methodLabel = {
  BANK_TRANSFER: 'Transfer bank (catatan manual)',
  CASH: 'Tunai',
  OTHER: 'Lainnya',
};
export class BillingError extends Error {
  constructor(public code: string) {
    super(code);
  }
}
export async function billingFetch(
  token: string,
  path: string,
  signal: AbortSignal,
  body?: string,
): Promise<unknown> {
  if (!validBillingToken(token)) throw new AccessDenied();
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
  const raw: unknown = await r.json().catch(() => undefined);
  if (r.status === 401 || r.status === 403) throw new AccessDenied();
  if (!r.ok)
    throw new BillingError(
      object(raw) &&
      typeof raw.code === 'string' &&
      [
        'INVALID_REQUEST',
        'BILLING_NOT_FOUND',
        'BILLING_STATE_CONFLICT',
        'BILLING_OPERATION_CONFLICT',
        'BILLING_CONFLICT',
      ].includes(raw.code)
        ? raw.code
        : 'BILLING_UNAVAILABLE',
    );
  return raw;
}
export type BillingReceipt = {
  operation_id: string;
  kind: 'ISSUE' | 'PAYMENT';
  business_id: string;
  invoice_id: string;
  reference: string;
  subscription_id: string;
  amount_rupiah: string;
  principal_id: string;
  grant_id: string;
  request_digest: string;
  recorded_at: string;
  reason: string;
  method?: keyof typeof methodLabel;
  evidence_reference?: string;
  enforcement_enabled: false;
};
export function parseReceipt(v: unknown): BillingReceipt {
  if (
    !object(v) ||
    !uuid(v.operation_id) ||
    !['ISSUE', 'PAYMENT'].includes(String(v.kind)) ||
    !uuid(v.business_id) ||
    !uuid(v.invoice_id) ||
    v.reference !== `LAME-INV-${v.invoice_id.toUpperCase()}` ||
    !uuid(v.subscription_id) ||
    !decimal(v.amount_rupiah) ||
    !uuid(v.principal_id) ||
    !uuid(v.grant_id) ||
    !hash(v.request_digest) ||
    !date(v.recorded_at) ||
    !text(v.reason) ||
    v.enforcement_enabled !== false
  )
    throw new Error('INVALID_RECEIPT');
  if (
    v.kind === 'ISSUE' &&
    (v.invoice_id !== v.operation_id ||
      v.method !== undefined ||
      v.evidence_reference !== undefined)
  )
    throw new Error('INVALID_ISSUE');
  if (
    v.kind === 'PAYMENT' &&
    (v.amount_rupiah === '0' ||
      !Object.hasOwn(methodLabel, String(v.method)) ||
      !text(v.evidence_reference))
  )
    throw new Error('INVALID_PAYMENT');
  return v as BillingReceipt;
}
export type Invoice = {
  id: string;
  business_id: string;
  business_name: string;
  subscription_id: string;
  publication_id: string;
  plan_id: string;
  version: string;
  snapshot_digest: string;
  plan_code: string;
  plan_name: string;
  period: { unit: 'DAYS' | 'MONTHS'; count: number };
  started_at: string;
  ends_at: string;
  issued_at: string;
  principal_id: string;
  reference: string;
  amount_rupiah: string;
  paid_rupiah: string;
  outstanding_rupiah: string;
  status: keyof typeof statusLabel;
  reason: string;
};
export function parseInvoice(v: unknown): Invoice {
  if (
    !object(v) ||
    !uuid(v.id) ||
    !uuid(v.business_id) ||
    !text(v.business_name) ||
    !uuid(v.subscription_id) ||
    !uuid(v.publication_id) ||
    !uuid(v.plan_id) ||
    !decimal(v.version) ||
    v.version === '0' ||
    !hash(v.snapshot_digest) ||
    !text(v.plan_code) ||
    !text(v.plan_name) ||
    !date(v.started_at) ||
    !date(v.ends_at) ||
    Date.parse(v.ends_at) <= Date.parse(v.started_at) ||
    !date(v.issued_at) ||
    !uuid(v.principal_id) ||
    v.reference !== `LAME-INV-${v.id.toUpperCase()}` ||
    !decimal(v.amount_rupiah) ||
    !decimal(v.paid_rupiah) ||
    !decimal(v.outstanding_rupiah) ||
    !object(v.period) ||
    !['DAYS', 'MONTHS'].includes(String(v.period.unit)) ||
    !Number.isInteger(v.period.count) ||
    Number(v.period.count) < 1 ||
    !text(v.reason)
  )
    throw new Error('INVALID_INVOICE');
  const total = BigInt(v.amount_rupiah),
    paid = BigInt(v.paid_rupiah),
    left = BigInt(v.outstanding_rupiah);
  if (
    paid > total ||
    total - paid !== left ||
    v.status !== (left === 0n ? 'PAID' : paid === 0n ? 'UNPAID' : 'PARTIAL')
  )
    throw new Error('INVALID_BALANCE');
  return v as Invoice;
}
export type Candidate = {
  business_id: string;
  business_name: string;
  subscription_id: string;
  plan_id: string;
  version: string;
  plan_name: string;
  amount_rupiah: string;
  started_at: string;
  ends_at: string;
};
export type BillingPage = {
  invoices: Invoice[];
  candidates: Candidate[];
  payments: BillingReceipt[];
  next_cursor?: string;
  observed_at: string;
  access_expires_at: string;
  enforcement_enabled: false;
};
export function parsePage(v: unknown, id?: string): BillingPage {
  if (
    !object(v) ||
    !Array.isArray(v.invoices) ||
    !Array.isArray(v.candidates) ||
    !Array.isArray(v.payments) ||
    !date(v.observed_at) ||
    !date(v.access_expires_at) ||
    v.enforcement_enabled !== false ||
    (v.next_cursor !== undefined && !text(v.next_cursor))
  )
    throw new Error('INVALID_PAGE');
  const invoices = v.invoices.map(parseInvoice),
    payments = v.payments.map(parseReceipt);
  const candidates = v.candidates.map((c: unknown): Candidate => {
    if (
      !object(c) ||
      !uuid(c.business_id) ||
      !text(c.business_name) ||
      !uuid(c.subscription_id) ||
      !uuid(c.plan_id) ||
      !decimal(c.version) ||
      c.version === '0' ||
      !text(c.plan_name) ||
      !decimal(c.amount_rupiah) ||
      !date(c.started_at) ||
      !date(c.ends_at) ||
      Date.parse(c.ends_at) <= Date.parse(c.started_at)
    )
      throw new Error('INVALID_CANDIDATE');
    return c as Candidate;
  });
  if (
    (id &&
      (invoices.length !== 1 ||
        invoices[0].id !== id ||
        payments.some(
          (p) =>
            p.invoice_id !== id ||
            p.business_id !== invoices[0].business_id ||
            p.kind !== 'PAYMENT',
        ))) ||
    (!id && payments.length > 0) ||
    new Set(invoices.map((i) => i.id)).size !== invoices.length ||
    new Set(payments.map((p) => p.operation_id)).size !== payments.length ||
    new Set(candidates.map((c) => c.subscription_id)).size !== candidates.length
  )
    throw new Error('INVALID_BINDING');
  return {
    invoices,
    payments,
    candidates,
    next_cursor: v.next_cursor as string | undefined,
    observed_at: v.observed_at,
    access_expires_at: v.access_expires_at,
    enforcement_enabled: false,
  };
}
export function billingSession(token: string, id?: string, candidates = false) {
  return readSession<BillingPage, [cursor?: string, status?: string]>(
    async (signal, cursor = '', status = '') => {
      if (id && !uuid(id)) throw new Error('INVALID_ID');
      const q = new URLSearchParams({ limit: '25' });
      if (cursor) q.set('cursor', cursor);
      if (status) q.set('status', status);
      const page = parsePage(
        await billingFetch(
          token,
          `/api/v1/platform/${candidates ? 'invoice-candidates' : id ? `invoices/${id}` : 'invoices'}?${q}`,
          signal,
        ),
        id,
      );
      if (cursor && cursor === page.next_cursor)
        throw new Error('INVALID_CURSOR');
      return page;
    },
  );
}
export type BillingIntent = {
  kind: 'ISSUE' | 'PAYMENT';
  path: string;
  business_id: string;
  invoice_id: string;
  subscription_id: string;
  amount_rupiah: string;
  body: { operation_id: string } & Record<string, unknown>;
};
