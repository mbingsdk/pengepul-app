import { afterEach, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { InvoicePrint } from './Billing';
import {
  billingSession,
  parseInvoice,
  parsePage,
  parseReceipt,
  type BillingIntent,
  type BillingReceipt,
  type Invoice,
} from './api';
import { billingWriter } from './writer';
const id = '00000000-0000-4000-8000-000000000001',
  business = '00000000-0000-4000-8000-000000000002',
  assignment = '00000000-0000-4000-8000-000000000003',
  person = '00000000-0000-4000-8000-000000000004',
  grant = '00000000-0000-4000-8000-000000000005',
  payment = '00000000-0000-4000-8000-000000000006';
const token = `lame_billing_${'a'.repeat(64)}`;
const invoice: Invoice = {
  id,
  business_id: business,
  business_name: 'Fixture <usaha>',
  subscription_id: assignment,
  publication_id: assignment,
  plan_id: assignment,
  version: '1',
  snapshot_digest: 'c'.repeat(64),
  plan_code: 'fixture',
  plan_name: 'Paket uji',
  period: { unit: 'MONTHS', count: 1 },
  started_at: '2026-10-28T00:00:00Z',
  ends_at: '2026-11-28T00:00:00Z',
  issued_at: '2026-10-28T00:00:00Z',
  principal_id: person,
  reference: `LAME-INV-${id.toUpperCase()}`,
  amount_rupiah: '9223372036854775807',
  paid_rupiah: '9223372036854775806',
  outstanding_rupiah: '1',
  status: 'PARTIAL',
  reason: 'Fixture',
};
const receipt: BillingReceipt = {
  operation_id: payment,
  kind: 'PAYMENT',
  business_id: business,
  invoice_id: id,
  reference: invoice.reference,
  subscription_id: assignment,
  amount_rupiah: '1',
  principal_id: person,
  grant_id: grant,
  request_digest: 'd'.repeat(64),
  recorded_at: '2026-10-28T00:00:00Z',
  method: 'CASH',
  evidence_reference: 'receipt:fixture:1',
  reason: 'Actual receipt',
  enforcement_enabled: false,
};
const observation = {
  observed_at: '2026-10-28T00:00:00Z',
  access_expires_at: '2026-10-28T01:00:00Z',
  enforcement_enabled: false,
};
const page = {
  invoices: [invoice],
  payments: [receipt],
  candidates: [],
  ...observation,
};
const intent = (): BillingIntent => ({
  kind: 'PAYMENT',
  path: `/api/v1/platform/invoices/${id}/payments`,
  business_id: business,
  invoice_id: id,
  subscription_id: assignment,
  amount_rupiah: '1',
  body: {
    operation_id: payment,
    business_id: business,
    amount_rupiah: '1',
    method: 'CASH',
    evidence_reference: 'receipt:fixture:1',
    payment_received_confirmed: true,
    reason: 'Actual receipt',
  },
});
const response = (v: unknown, status = 200) =>
  new Response(JSON.stringify(v), { status });
const settle = () => new Promise((r) => setTimeout(r, 0));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
it('keeps exact int64 balances, rejects overflow, overpayment and fabricated status', () => {
  expect(parseInvoice(invoice).outstanding_rupiah).toBe('1');
  for (const change of [
    { amount_rupiah: '9223372036854775808' },
    { paid_rupiah: '9223372036854775807' },
    { outstanding_rupiah: '2' },
    { status: 'PAID' },
    { amount_rupiah: 1005 },
  ])
    expect(() => parseInvoice({ ...invoice, ...change })).toThrow();
  expect(() => parseReceipt({ ...receipt, amount_rupiah: '0' })).toThrow();
});
it('binds history to invoice and tenant and requires actual immutable receipt identity', () => {
  expect(parsePage(page, id).payments[0].operation_id).toBe(payment);
  expect(() =>
    parsePage({ ...page, payments: [{ ...receipt, business_id: person }] }, id),
  ).toThrow();
  expect(() =>
    parsePage({ ...page, payments: [receipt, receipt] }, id),
  ).toThrow();
  expect(() => parseReceipt({ ...receipt, reference: 'fake' })).toThrow();
  expect(() => parsePage({ ...page, enforcement_enabled: true }, id)).toThrow();
});
it('zero invoice is settled without inventing a payment', () => {
  const zero = parseInvoice({
    ...invoice,
    amount_rupiah: '0',
    paid_rupiah: '0',
    outstanding_rupiah: '0',
    status: 'PAID',
  });
  const html = renderToStaticMarkup(
    <InvoicePrint invoice={zero} observed={observation.observed_at} />,
  );
  expect(html).toContain('Rp0, tanpa pembayaran');
  expect(html).toContain('Lunas · Rp0, tanpa pembayaran');
  expect(html).not.toContain('Â');
  expect(html).toContain('Bukan faktur pajak');
  expect(html).toContain('bukan bukti verifikasi bank');
  expect(html).toContain('Fixture &lt;usaha&gt;');
});
it('tenant, plan and commercial credentials do not imply billing scope', async () => {
  const fetcher = vi.fn();
  vi.stubGlobal('fetch', fetcher);
  const s = billingSession(`lame_commercial_${'a'.repeat(64)}`);
  await s.load();
  expect(s.snapshot().kind).toBe('denied');
  expect(fetcher).not.toHaveBeenCalled();
  const w = billingWriter();
  const factory = vi.fn(intent);
  w.start(`lame_plan_${'b'.repeat(64)}`, factory);
  expect(factory).not.toHaveBeenCalled();
  w.dispose();
  s.clear();
});
it('double tap and response loss recover the original payment without a replacement ID', async () => {
  const fetcher = vi
    .fn()
    .mockRejectedValueOnce(new Error('lost after commit'))
    .mockResolvedValueOnce(response({ receipt }));
  vi.stubGlobal('fetch', fetcher);
  const w = billingWriter(),
    factory = vi.fn(intent);
  w.start(token, factory);
  w.start(token, factory);
  await settle();
  expect(factory).toHaveBeenCalledTimes(1);
  w.reset();
  expect(w.snapshot().kind).toBe('unknown');
  await w.recover();
  expect(w.snapshot().kind).toBe('accepted');
  expect(fetcher.mock.calls[1][0]).toBe(
    `/api/v1/platform/invoice-operations/${payment}`,
  );
  expect(fetcher.mock.calls[1][1].method).toBe('GET');
  w.dispose();
});
it('retry sends byte-identical intent and proof; revoked authority retains original intent', async () => {
  const fetcher = vi
    .fn()
    .mockRejectedValueOnce(new Error('network'))
    .mockResolvedValueOnce(response({}, 403))
    .mockResolvedValueOnce(response({ receipt }));
  vi.stubGlobal('fetch', fetcher);
  const w = billingWriter();
  w.start(token, intent);
  await settle();
  await w.retry();
  expect(w.snapshot().kind).toBe('denied');
  expect(fetcher.mock.calls[1][1].body).toBe(fetcher.mock.calls[0][1].body);
  await w.recover(`lame_billing_${'b'.repeat(64)}`);
  expect(w.snapshot().receipt?.operation_id).toBe(payment);
  w.dispose();
});
it('mismatched receipt stays unknown while safely rejected overpayment can be reviewed again', async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(response({ ...receipt, business_id: person }))
    .mockResolvedValueOnce(response({ code: 'BILLING_STATE_CONFLICT' }, 409));
  vi.stubGlobal('fetch', fetcher);
  const w = billingWriter();
  w.start(token, intent);
  await settle();
  expect(w.snapshot().kind).toBe('unknown');
  await w.retry();
  expect(w.snapshot().kind).toBe('rejected');
  w.reset();
  expect(w.snapshot().kind).toBe('idle');
  w.dispose();
});
it('failed, expired and late reads clear balances rather than retaining stale evidence', async () => {
  vi.useFakeTimers();
  let resolve!: (r: Response) => void;
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(response(page))
    .mockResolvedValueOnce(response({}, 503))
    .mockImplementationOnce(
      () =>
        new Promise<Response>((r) => {
          resolve = r;
        }),
    )
    .mockResolvedValueOnce(response(page));
  vi.stubGlobal('fetch', fetcher);
  const s = billingSession(token, id);
  await s.load();
  expect(s.snapshot().kind).toBe('ready');
  await s.load();
  expect(s.snapshot()).toEqual({ kind: 'error' });
  const pending = s.load();
  s.clear();
  resolve(response(page));
  await pending;
  expect(s.snapshot()).toEqual({ kind: 'idle' });
  await s.load();
  vi.advanceTimersByTime(3600001);
  expect(s.snapshot()).toEqual({ kind: 'denied' });
  s.clear();
});
it('leaving read access forgets the write bearer while preserving the uncertain operation for authenticated recovery', async () => {
  const fetcher = vi
    .fn()
    .mockRejectedValueOnce(new Error('response lost'))
    .mockResolvedValueOnce(response({ receipt }));
  vi.stubGlobal('fetch', fetcher);
  const w = billingWriter();
  w.start(token, intent);
  await settle();
  w.clearCredential();
  expect(w.snapshot().kind).toBe('denied');
  expect(w.snapshot().intent?.body.operation_id).toBe(payment);
  await w.retry();
  await w.recover();
  expect(fetcher).toHaveBeenCalledTimes(1);
  await w.recover(`lame_billing_${'c'.repeat(64)}`);
  expect(w.snapshot().kind).toBe('accepted');
  expect(fetcher.mock.calls[1][1].method).toBe('GET');
  w.dispose();
});
