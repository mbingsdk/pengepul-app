import { afterEach, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  decimal,
  parseDraft,
  parsePage,
  priceLabel,
  limitLabel,
  planSession,
  type Draft,
  type Receipt,
  type Page,
} from './api';
import { planWriter } from './writer';
import { PlanEvidence } from './PlanCatalog';
import { PlanForm } from './PlanForm';
const id = '00000000-0000-4000-8000-000000000001',
  operation = '00000000-0000-4000-8000-000000000002',
  person = '00000000-0000-4000-8000-000000000003',
  grant = '00000000-0000-4000-8000-000000000004',
  token = `lame_plan_${'a'.repeat(64)}`;
const draft: Draft = {
  code: 'fixture_only',
  name: 'Disposable <draft>',
  description: 'Not a commercial package',
  period: null,
  price_rupiah: null,
  entitlements: {
    features: [],
    users: { mode: 'UNSPECIFIED', value: null },
    devices: { mode: 'UNSPECIFIED', value: null },
    usage: [],
  },
};
const receipt: Receipt = {
  plan_id: id,
  version: '1',
  operation_id: operation,
  principal_id: person,
  status: 'DRAFT',
  draft,
  snapshot_digest: 'b'.repeat(64),
  reason: 'Explicit fixture',
  recorded_at: '2026-10-28T00:00:00Z',
  grant_id: grant,
  request_digest: 'c'.repeat(64),
  publication_enabled: false,
};
const page: Page = {
  plans: [receipt],
  observed_at: '2026-10-28T00:00:00Z',
  access_expires_at: '2026-10-28T01:00:00Z',
  publication_enabled: false,
};
const intent = () => ({
  plan_id: id,
  operation_id: operation,
  expected_version: '0',
  reason: receipt.reason,
  draft,
});
const response = (v: unknown, status = 200) =>
  new Response(JSON.stringify(v), { status });
const settle = () => new Promise((r) => setTimeout(r, 0));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
it('keeps Rupiah and capacities exact above JS safe integer and at int64 max', () => {
  expect(decimal('9007199254740993')).toBe(true);
  expect(priceLabel('9007199254740993')).toContain('9.007.199.254.740.993');
  expect(decimal('9223372036854775807')).toBe(true);
  for (const v of [
    '9223372036854775808',
    '1.5',
    '1e2',
    '-1',
    '01',
    9007199254740992,
  ])
    expect(decimal(v)).toBe(false);
  expect(priceLabel(null)).toBe('Belum ditetapkan');
  expect(priceLabel('0')).toBe('Rp0');
  expect(limitLabel({ mode: 'CAPPED', value: '0' })).toBe('0');
  expect(limitLabel({ mode: 'UNLIMITED', value: null })).toBe('Tanpa batas');
  expect(
    parseDraft({ ...draft, price_rupiah: '9223372036854775807' }).price_rupiah,
  ).toBe('9223372036854775807');
  expect(() => parseDraft({ ...draft, price_rupiah: 1 })).toThrow();
});
it('distinguishes feature availability, zero cap, unspecified and unlimited', () => {
  const d = parseDraft({
    ...draft,
    entitlements: {
      ...draft.entitlements,
      features: [{ code: 'sales', available: false }],
      users: { mode: 'CAPPED', value: '0' },
      devices: { mode: 'UNLIMITED', value: null },
    },
  });
  expect(d.entitlements.features[0].available).toBe(false);
  expect(d.entitlements.users.value).toBe('0');
  for (const ent of [
    { ...d.entitlements, features: [{ code: 'sales' }] },
    { ...d.entitlements, users: { mode: 'UNLIMITED', value: '0' } },
    {
      ...d.entitlements,
      features: [d.entitlements.features[0], d.entitlements.features[0]],
    },
  ])
    expect(() => parseDraft({ ...draft, entitlements: ent })).toThrow();
});
it('projects safe versions and rejects published/gated/foreign or unsafe pages', () => {
  expect(parsePage({ ...page, private_ticket: 'secret' })).not.toHaveProperty(
    'private_ticket',
  );
  expect(parsePage(page).plans[0]).not.toHaveProperty('grant_id');
  for (const changed of [
    { ...page, publication_enabled: true },
    { ...page, plans: [{ ...receipt, status: 'PUBLISHED' }] },
    { ...page, plans: [{ ...receipt, version: 1 }] },
  ])
    expect(() => parsePage(changed)).toThrow();
  expect(() => parsePage(page, operation)).toThrow();
});
it('clears revoked, failed and late reads without storing credentials', async () => {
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
    );
  vi.stubGlobal('fetch', fetcher);
  const s = planSession(token);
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
  expect(s.snapshot().kind).toBe('idle');
  expect(fetcher.mock.calls[0][1]).toMatchObject({
    cache: 'no-store',
    credentials: 'omit',
    redirect: 'error',
  });
});
it('double tap, lost response and retry retain one immutable draft intent', async () => {
  const fetcher = vi
    .fn()
    .mockRejectedValueOnce(new Error('lost'))
    .mockResolvedValueOnce(response(receipt));
  vi.stubGlobal('fetch', fetcher);
  const w = planWriter(),
    factory = vi.fn(intent);
  w.start(token, factory);
  w.start(token, factory);
  await settle();
  expect(factory).toHaveBeenCalledTimes(1);
  expect(w.snapshot().kind).toBe('unknown');
  w.reset();
  expect(w.snapshot().kind).toBe('unknown');
  await w.retry();
  expect(w.snapshot().kind).toBe('accepted');
  expect(fetcher.mock.calls[0][1].body).toBe(fetcher.mock.calls[1][1].body);
  w.dispose();
});
it('GET recovery uses original operation and rejects mismatched snapshots', async () => {
  const fetcher = vi
    .fn()
    .mockRejectedValueOnce(new Error('lost'))
    .mockResolvedValueOnce(
      response({
        receipt: { ...receipt, draft: { ...draft, name: 'changed' } },
      }),
    )
    .mockResolvedValueOnce(response({ receipt }));
  vi.stubGlobal('fetch', fetcher);
  const w = planWriter();
  w.start(token, intent);
  await settle();
  await w.recover();
  expect(w.snapshot().kind).toBe('unknown');
  await w.recover(`lame_plan_${'d'.repeat(64)}`);
  expect(w.snapshot().kind).toBe('accepted');
  expect(fetcher.mock.calls[2][0]).toBe(
    `/api/v1/platform/plan-operations/${operation}`,
  );
  expect(fetcher.mock.calls[2][1].method).toBe('GET');
  w.dispose();
});
it('new form has no invented price/name/limit and evidence is escaped', () => {
  const html = renderToStaticMarkup(<PlanForm onSave={() => {}} />);
  expect(html).toContain('Belum ditetapkan');
  expect(html).not.toContain('value="0"');
  expect(html).not.toContain('Rp');
  expect(html).not.toContain('Paket Pro');
  const evidence = renderToStaticMarkup(<PlanEvidence version={receipt} />);
  expect(evidence).toContain('&lt;draft&gt;');
  expect(evidence).toContain('Draft');
  expect(evidence).not.toContain('Terapkan');
});
