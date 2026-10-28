import { afterEach, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { parseVersion, type Version } from '../plans/api';
import {
  parseCommercialReceipt,
  parsePublications,
  parseSubscription,
  publicationSession,
  subscriptionSession,
  commercialEligible,
  type CommercialReceipt,
  type CommercialIntent,
} from './api';
import { commercialWriter } from './writer';
import { SubscriptionEvidence } from './SubscriptionPanel';
const id = '00000000-0000-4000-8000-000000000001',
  op = '00000000-0000-4000-8000-000000000002',
  person = '00000000-0000-4000-8000-000000000003',
  grant = '00000000-0000-4000-8000-000000000004',
  business = '00000000-0000-4000-8000-000000000005',
  pub = '00000000-0000-4000-8000-000000000006',
  proposal = '00000000-0000-4000-8000-000000000007';
const token = `lame_commercial_${'a'.repeat(64)}`,
  reader = `lame_plan_${'b'.repeat(64)}`,
  directory = `lame_platform_${'c'.repeat(64)}`;
const version: Version = {
  plan_id: id,
  version: '1',
  operation_id: op,
  principal_id: person,
  status: 'PUBLISHED',
  publication: { operation_id: pub, recorded_at: '2026-10-28T00:00:00Z' },
  draft: {
    code: 'fixture',
    name: 'Fixture <offer>',
    description: '',
    period: { unit: 'MONTHS', count: 1 },
    price_rupiah: '0',
    entitlements: {
      features: [{ code: 'fixture', available: false }],
      users: { mode: 'CAPPED', value: '0' },
      devices: { mode: 'UNLIMITED', value: null },
      usage: [],
    },
  },
  snapshot_digest: 'd'.repeat(64),
  reason: 'Fixture',
  recorded_at: '2026-10-28T00:00:00Z',
};
const receipt: CommercialReceipt = {
  operation_id: op,
  kind: 'ASSIGN',
  plan_id: id,
  version: '1',
  snapshot_digest: version.snapshot_digest,
  principal_id: person,
  grant_id: grant,
  request_digest: 'e'.repeat(64),
  recorded_at: '2026-10-28T00:00:00Z',
  business_id: business,
  publication_id: pub,
  started_at: '2026-10-28T00:00:00Z',
  ends_at: '2026-11-28T00:00:00Z',
  enforcement_enabled: false,
};
const observation = {
  observed_at: '2026-10-28T00:00:00Z',
  access_expires_at: '2026-10-28T01:00:00Z',
  enforcement_enabled: false,
};
const page = {
  business_id: business,
  status: 'ACTIVE',
  history: [receipt],
  offer: version,
  ...observation,
};
const intent = (): CommercialIntent => ({
  kind: 'ASSIGN',
  path: `/api/v1/platform/tenants/${business}/subscription`,
  plan_id: id,
  version: '1',
  snapshot_digest: version.snapshot_digest,
  business_id: business,
  publication_id: pub,
  body: {
    operation_id: op,
    plan_id: id,
    version: '1',
    snapshot_digest: version.snapshot_digest,
    publication_id: pub,
    reason: 'Explicit fixture',
  },
});
const response = (v: unknown, status = 200) =>
  new Response(JSON.stringify(v), { status });
const settle = () => new Promise((r) => setTimeout(r, 0));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
it('published state requires actual immutable publication metadata; incomplete drafts are ineligible', () => {
  expect(parseVersion(version).publication?.operation_id).toBe(pub);
  expect(() => parseVersion({ ...version, publication: undefined })).toThrow();
  expect(commercialEligible(version)).toBe(true);
  expect(
    commercialEligible({
      ...version,
      draft: { ...version.draft, price_rupiah: null },
    }),
  ).toBe(false);
  expect(
    commercialEligible({
      ...version,
      draft: {
        ...version.draft,
        entitlements: {
          ...version.draft.entitlements,
          users: { mode: 'UNSPECIFIED', value: null },
        },
      },
    }),
  ).toBe(false);
});
it('only published exact offers may be selected, and proposal sources stay bound', () => {
  expect(
    parsePublications({ proposals: [], offers: [version], ...observation })
      .offers[0].draft.price_rupiah,
  ).toBe('0');
  expect(() =>
    parsePublications({
      proposals: [],
      offers: [{ ...version, status: 'DRAFT', publication: undefined }],
      ...observation,
    }),
  ).toThrow();
  const p = {
    id: proposal,
    plan_id: id,
    version: '1',
    snapshot_digest: version.snapshot_digest,
    proposer_id: person,
    recorded_at: observation.observed_at,
    expires_at: observation.access_expires_at,
    zero_price_confirmed: true,
    reason: 'Explicit zero',
    state: 'PENDING',
  };
  expect(
    parsePublications({ proposals: [p], offers: [], ...observation }, version)
      .proposals[0].zero_price_confirmed,
  ).toBe(true);
  expect(() =>
    parsePublications(
      {
        proposals: [{ ...p, snapshot_digest: 'f'.repeat(64) }],
        offers: [],
        ...observation,
      },
      version,
    ),
  ).toThrow();
});
it('subscription checks tenant, publication, exact version, hash and server interval rather than assuming entitlement', () => {
  expect(parseSubscription(page, business).status).toBe('ACTIVE');
  for (const changed of [
    { ...page, enforcement_enabled: true },
    { ...page, business_id: id },
    { ...page, status: 'EXPIRED' },
    { ...page, offer: { ...version, version: '2' } },
    {
      ...page,
      offer: {
        ...version,
        publication: { ...version.publication, operation_id: op },
      },
    },
    { ...page, history: [] },
    { ...page, history: [{ ...receipt, ends_at: receipt.started_at }] },
  ])
    expect(() => parseSubscription(changed, business)).toThrow();
  const expired = parseSubscription(
    {
      ...page,
      status: 'EXPIRED',
      observed_at: '2026-12-01T00:00:00Z',
      access_expires_at: '2026-12-01T01:00:00Z',
    },
    business,
  );
  expect(expired.status).toBe('EXPIRED');
  expect(expired.enforcement_enabled).toBe(false);
});
it('old lifecycle/plan credentials cannot start commercial writes and write-only tokens cannot read offers', async () => {
  const fetcher = vi.fn();
  vi.stubGlobal('fetch', fetcher);
  const w = commercialWriter(),
    factory = vi.fn(intent);
  w.start(`lame_approval_${'a'.repeat(64)}`, factory);
  w.start(reader, factory);
  expect(factory).not.toHaveBeenCalled();
  const s = publicationSession(token);
  await s.load();
  expect(s.snapshot().kind).toBe('denied');
  expect(fetcher).not.toHaveBeenCalled();
  s.clear();
  w.dispose();
});
it('double tap and response-loss recovery preserve the same operation and published tuple', async () => {
  const fetcher = vi
    .fn()
    .mockRejectedValueOnce(new Error('lost'))
    .mockResolvedValueOnce(response({ receipt }));
  vi.stubGlobal('fetch', fetcher);
  const w = commercialWriter(),
    factory = vi.fn(intent);
  w.start(token, factory);
  w.start(token, factory);
  await settle();
  expect(factory).toHaveBeenCalledTimes(1);
  expect(w.snapshot().kind).toBe('unknown');
  w.reset();
  expect(w.snapshot().kind).toBe('unknown');
  await w.recover();
  expect(w.snapshot().kind).toBe('accepted');
  expect(fetcher.mock.calls[1][0]).toBe(
    `/api/v1/platform/commercial-operations/${op}`,
  );
  expect(fetcher.mock.calls[1][1].method).toBe('GET');
  w.dispose();
});
it('self-approval is a terminal rejection; mismatched receipt remains unknown; revocation retains original intent', async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(
      response({ code: 'INDEPENDENT_OPERATOR_REQUIRED' }, 403),
    )
    .mockResolvedValueOnce(response({ ...receipt, publication_id: op }))
    .mockResolvedValueOnce(response({}, 403));
  vi.stubGlobal('fetch', fetcher);
  const w = commercialWriter();
  w.start(token, intent);
  await settle();
  expect(w.snapshot().kind).toBe('rejected');
  w.reset();
  w.start(token, intent);
  await settle();
  expect(w.snapshot().kind).toBe('unknown');
  await w.retry();
  expect(w.snapshot().kind).toBe('denied');
  expect(w.snapshot().intent?.body.operation_id).toBe(op);
  w.dispose();
});
it('read failures, revocation, expiry and late response cannot restore protected subscription data', async () => {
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
    );
  vi.stubGlobal('fetch', fetcher);
  const s = subscriptionSession(directory, business);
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
});
it('evidence distinguishes metadata from operational enforcement and escapes content', () => {
  const html = renderToStaticMarkup(
    <SubscriptionEvidence page={parseSubscription(page, business)} />,
  );
  expect(html).toContain('Subscription berjalan');
  expect(html).toContain('Fixture &lt;offer&gt;');
  expect(html).toContain('Rp0');
  expect(html).not.toContain('<button');
  expect(() =>
    parseCommercialReceipt({ ...receipt, enforcement_enabled: true }),
  ).toThrow();
});
