import { afterEach, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  entitlementSession,
  parseEntitlement,
  type EntitlementPreview,
  type Limit,
} from './api';
import { EntitlementEvidence } from './EntitlementPanel';
const business = '00000000-0000-4000-8000-000000000001',
  operation = '00000000-0000-4000-8000-000000000002',
  invoice = '00000000-0000-4000-8000-000000000003',
  plan = '00000000-0000-4000-8000-000000000004',
  publication = '00000000-0000-4000-8000-000000000005';
const token = `lame_entitlement_${'a'.repeat(64)}`;
const limit = (mode: Limit['mode'], value: string | null = null): Limit => ({
  mode,
  value,
  measurement_status: 'NOT_MEASURED',
  used: null,
  remaining: null,
  exceeded: null,
});
const page: EntitlementPreview = {
  business_id: business,
  observed_at: '2026-10-28T00:00:00Z',
  access_expires_at: '2026-10-28T01:00:00Z',
  enforcement_enabled: false,
  subscription: {
    status: 'ACTIVE',
    operation_id: operation,
    started_at: '2026-10-27T00:00:00Z',
    ends_at: '2026-11-27T00:00:00Z',
  },
  trial: { status: 'NOT_STARTED' },
  invoice: {
    status: 'PARTIAL',
    id: invoice,
    reference: `LAME-INV-${invoice.toUpperCase()}`,
    subscription_id: operation,
    amount_rupiah: '1005',
    outstanding_rupiah: '300',
  },
  payments: {
    status: 'RECORDED',
    count: '1',
    total_rupiah: '705',
    last_recorded_at: '2026-10-27T00:01:00Z',
  },
  entitlement: {
    state: 'RESOLVED',
    reason: 'EXACT_PUBLISHED_VERSION',
    access_decision: 'NOT_EVALUATED',
    offer: {
      plan_id: plan,
      version: '1',
      publication_id: publication,
      snapshot_digest: 'b'.repeat(64),
      code: 'fixture',
      name: 'Fixture <offer>',
      price_rupiah: '1005',
      period: { unit: 'MONTHS', count: 1 },
    },
    features: [
      { code: 'included', availability: 'INCLUDED' },
      { code: 'excluded', availability: 'NOT_INCLUDED' },
    ],
    users: limit('CAPPED', '0'),
    devices: limit('UNLIMITED'),
    usage: [
      {
        code: 'capacity',
        unit: 'GRAM',
        window: 'PER_PERIOD',
        limit: limit('CAPPED', '9223372036854775807'),
      },
    ],
  },
};
const response = (v: unknown, status = 200) =>
  new Response(JSON.stringify(v), { status });
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
it('keeps explicit zero caps, max int64 capacity, and unknown measurements distinct from unlimited', () => {
  const parsed = parseEntitlement(page, business);
  expect(parsed.entitlement.users.value).toBe('0');
  expect(parsed.entitlement.devices.mode).toBe('UNLIMITED');
  expect(parsed.entitlement.usage[0].limit.value).toBe('9223372036854775807');
  for (const change of [
    { used: '0' },
    { remaining: '0' },
    { exceeded: false },
    { value: '9223372036854775808' },
  ])
    expect(() =>
      parseEntitlement(
        {
          ...page,
          entitlement: {
            ...page.entitlement,
            users: { ...page.entitlement.users, ...change },
          },
        },
        business,
      ),
    ).toThrow();
  expect(() =>
    parseEntitlement({ ...page, enforcement_enabled: true }, business),
  ).toThrow();
  expect(() =>
    parseEntitlement(
      {
        ...page,
        entitlement: { ...page.entitlement, access_decision: 'ALLOW' },
      },
      business,
    ),
  ).toThrow();
});
it('reconciles independent invoice and payment facts without turning PAID or EXPIRED into operational access', () => {
  expect(parseEntitlement(page, business).invoice.status).toBe('PARTIAL');
  const expired = {
    ...page,
    observed_at: '2026-12-28T00:00:00Z',
    access_expires_at: '2026-12-28T01:00:00Z',
    subscription: { ...page.subscription, status: 'EXPIRED' },
    invoice: { ...page.invoice, status: 'PAID', outstanding_rupiah: '0' },
    payments: { ...page.payments, count: '2', total_rupiah: '1005' },
  };
  const p = parseEntitlement(expired, business);
  expect(p.entitlement.state).toBe('RESOLVED');
  expect(p.entitlement.access_decision).toBe('NOT_EVALUATED');
  expect(p.enforcement_enabled).toBe(false);
  expect(() =>
    parseEntitlement(
      { ...page, invoice: { ...page.invoice, outstanding_rupiah: '301' } },
      business,
    ),
  ).toThrow();
  expect(() =>
    parseEntitlement(
      { ...page, payments: { ...page.payments, total_rupiah: '1006' } },
      business,
    ),
  ).toThrow();
});
it('rejects wrong tenant, substituted assignment, latest draft price and invented active status', () => {
  expect(() => parseEntitlement(page, plan)).toThrow();
  expect(() =>
    parseEntitlement(
      { ...page, invoice: { ...page.invoice, subscription_id: plan } },
      business,
    ),
  ).toThrow();
  expect(() =>
    parseEntitlement(
      {
        ...page,
        entitlement: {
          ...page.entitlement,
          offer: { ...page.entitlement.offer, price_rupiah: '9999' },
        },
      },
      business,
    ),
  ).toThrow();
  expect(() =>
    parseEntitlement(
      {
        ...page,
        subscription: {
          ...page.subscription,
          started_at: '2026-12-27T00:00:00Z',
          ends_at: '2027-01-27T00:00:00Z',
        },
      },
      business,
    ),
  ).toThrow();
});
it('trial-only UNKNOWN cannot acquire a default offer or unlimited limits', () => {
  const unknown = {
    ...page,
    subscription: { status: 'NOT_ASSIGNED' },
    trial: page.subscription,
    invoice: {
      status: 'NOT_ISSUED',
      amount_rupiah: null,
      outstanding_rupiah: null,
    },
    payments: {
      status: 'NONE',
      count: '0',
      total_rupiah: '0',
      last_recorded_at: null,
    },
    entitlement: {
      ...page.entitlement,
      state: 'UNKNOWN',
      reason: 'NO_SUBSCRIPTION',
      offer: undefined,
      features: [],
      users: limit('UNKNOWN'),
      devices: limit('UNKNOWN'),
      usage: [],
    },
  };
  const p = parseEntitlement(unknown, business);
  expect(p.entitlement.state).toBe('UNKNOWN');
  expect(p.trial.status).toBe('ACTIVE');
  expect(() =>
    parseEntitlement(
      {
        ...unknown,
        entitlement: { ...unknown.entitlement, users: limit('UNLIMITED') },
      },
      business,
    ),
  ).toThrow();
  const html = renderToStaticMarkup(<EntitlementEvidence page={p} />);
  expect(html).toContain('Entitlement belum diketahui');
  expect(html).not.toContain('Tanpa batas pada paket');
});
it('clock uncertainty keeps invoice facts separate while entitlement remains UNKNOWN', () => {
  const p = parseEntitlement(
    {
      ...page,
      subscription: {
        ...page.subscription,
        status: 'UNKNOWN',
        started_at: '2026-12-27T00:00:00Z',
        ends_at: '2027-01-27T00:00:00Z',
      },
      entitlement: {
        ...page.entitlement,
        state: 'UNKNOWN',
        reason: 'SUBSCRIPTION_TIME_UNKNOWN',
        offer: undefined,
        features: [],
        users: limit('UNKNOWN'),
        devices: limit('UNKNOWN'),
        usage: [],
      },
    },
    business,
  );
  expect(p.invoice.status).toBe('PARTIAL');
  expect(p.entitlement.state).toBe('UNKNOWN');
});
it('requires the independent preview bearer and uses the exact tenant read-only no-store route', async () => {
  const fetcher = vi.fn().mockResolvedValue(response(page));
  vi.stubGlobal('fetch', fetcher);
  const denied = entitlementSession(`lame_billing_${'b'.repeat(64)}`, business);
  await denied.load();
  expect(denied.snapshot().kind).toBe('denied');
  expect(fetcher).not.toHaveBeenCalled();
  const s = entitlementSession(token, business);
  await s.load();
  expect(s.snapshot().kind).toBe('ready');
  expect(fetcher.mock.calls[0][0]).toBe(
    `/api/v1/platform/tenants/${business}/entitlement-preview`,
  );
  expect(fetcher.mock.calls[0][1]).toMatchObject({
    cache: 'no-store',
    credentials: 'omit',
    redirect: 'error',
    headers: { Authorization: `Bearer ${token}` },
  });
  s.clear();
  denied.clear();
});
it('failed, revoked, expired and late reads never restore a prior preview', async () => {
  vi.useFakeTimers();
  let resolve!: (r: Response) => void;
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(response(page))
    .mockResolvedValueOnce(response({}, 503))
    .mockResolvedValueOnce(response({}, 403))
    .mockImplementationOnce(
      () =>
        new Promise<Response>((r) => {
          resolve = r;
        }),
    )
    .mockResolvedValueOnce(response(page));
  vi.stubGlobal('fetch', fetcher);
  const s = entitlementSession(token, business);
  await s.load();
  expect(s.snapshot().kind).toBe('ready');
  await s.load();
  expect(s.snapshot()).toEqual({ kind: 'error' });
  await s.load();
  expect(s.snapshot()).toEqual({ kind: 'denied' });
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
it('renders actual configured features, unmeasured usage and independent commercial facts with escaped text', () => {
  const html = renderToStaticMarkup(
    <EntitlementEvidence page={parseEntitlement(page, business)} />,
  );
  expect(html).toContain('Fixture &lt;offer&gt;');
  expect(html).toContain('Enforcement OFF');
  expect(html).toContain('tidak mengaktifkan modul');
  expect(html.match(/Pemakaian: Belum diukur/g)).toHaveLength(3);
  expect(html).not.toContain('Pemakaian: 0');
  expect(html).toContain('Termasuk dalam paket');
  expect(html).toContain('Tidak tersedia pada paket');
  expect(html).toContain('Bukan verifikasi bank');
});
