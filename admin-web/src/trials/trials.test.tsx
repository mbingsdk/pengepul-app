import { afterEach, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  parseTrialPage,
  trialSession,
  type TrialReceipt,
  type TrialPage,
} from './api';
import { trialWriter } from './writer';
import { TrialHistory } from './TrialPanel';
const id = '00000000-0000-4000-8000-000000000001',
  business = '00000000-0000-4000-8000-000000000002',
  person = '00000000-0000-4000-8000-000000000003',
  grant = '00000000-0000-4000-8000-000000000004';
const reader = `lame_platform_${'a'.repeat(64)}`,
  writerToken = `lame_trial_${'b'.repeat(64)}`;
const receipt: TrialReceipt = {
  operation_id: id,
  business_id: business,
  principal_id: person,
  grant_id: grant,
  kind: 'STARTED',
  duration_days: 1,
  reason: '<script>reviewed</script>',
  request_digest: 'c'.repeat(64),
  started_at: '2026-10-28T00:00:00Z',
  ends_at: '2026-10-29T00:00:00Z',
  enforcement_enabled: false,
};
const page: TrialPage = {
  business_id: business,
  status: 'ACTIVE',
  history: [receipt],
  observed_at: '2026-10-28T01:00:00Z',
  access_expires_at: '2026-10-28T02:00:00Z',
  enforcement_enabled: false,
};
const intent = () => ({
  business_id: business,
  operation_id: id,
  duration_days: 1,
  reason: receipt.reason,
});
const response = (value: unknown, status = 200) =>
  new Response(JSON.stringify(value), { status });
const settle = () => new Promise((r) => setTimeout(r, 0));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it('projects real trial history and validates server-derived status, scope and tenant', async () => {
  expect(
    parseTrialPage({ ...page, private_ticket: 'secret' }, business),
  ).not.toHaveProperty('private_ticket');
  for (const altered of [
    { ...page, status: 'NOT_STARTED' },
    { ...page, history: [] },
    { ...page, business_id: id },
    { ...page, enforcement_enabled: true },
    { ...page, history: [receipt, receipt] },
    { ...page, history: [{ ...receipt, duration_days: 90 }] },
    { ...page, status: 'EXPIRED' },
  ])
    expect(() => parseTrialPage(altered, business)).toThrow();
  expect(
    parseTrialPage(
      {
        ...page,
        status: 'EXPIRED',
        observed_at: receipt.ends_at,
        access_expires_at: '2026-10-30T00:00:00Z',
      },
      business,
    ).status,
  ).toBe('EXPIRED');
  const fetcher = vi.fn().mockResolvedValue(response(page));
  vi.stubGlobal('fetch', fetcher);
  const denied = trialSession(writerToken, business);
  await denied.load();
  expect(denied.snapshot().kind).toBe('denied');
  expect(fetcher).not.toHaveBeenCalled();
  denied.clear();
  const session = trialSession(reader, business);
  await session.load();
  expect(session.snapshot().kind).toBe('ready');
  expect(fetcher).toHaveBeenCalledWith(
    `/api/v1/platform/tenants/${business}/trial`,
    expect.objectContaining({
      method: 'GET',
      credentials: 'omit',
      cache: 'no-store',
    }),
  );
  session.clear();
});
it('clears trial data after read error, revocation and late responses', async () => {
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
  const session = trialSession(reader, business);
  await session.load();
  await session.load();
  expect(session.snapshot()).toEqual({ kind: 'error' });
  await session.load();
  expect(session.snapshot()).toEqual({ kind: 'denied' });
  const pending = session.load();
  session.clear();
  resolve(response(page));
  await pending;
  expect(session.snapshot()).toEqual({ kind: 'idle' });
});
it('rejects directory credentials as a writer before minting an operation', () => {
  const w = trialWriter(),
    factory = vi.fn(intent);
  w.start(reader, factory);
  expect(factory).not.toHaveBeenCalled();
  expect(w.snapshot().kind).toBe('idle');
  w.dispose();
});
it('double tap and response-loss retry keep one ID and identical content', async () => {
  const fetcher = vi
    .fn()
    .mockRejectedValueOnce(new Error('lost response'))
    .mockResolvedValueOnce(response(receipt));
  vi.stubGlobal('fetch', fetcher);
  const w = trialWriter(),
    factory = vi.fn(intent);
  w.start(writerToken, factory);
  w.start(writerToken, factory);
  await settle();
  expect(factory).toHaveBeenCalledTimes(1);
  expect(w.snapshot().kind).toBe('unknown');
  w.reset();
  expect(w.snapshot().kind).toBe('unknown');
  await w.retry();
  expect(w.snapshot().kind).toBe('accepted');
  expect(fetcher.mock.calls[0][1].body).toBe(fetcher.mock.calls[1][1].body);
  expect(fetcher).toHaveBeenCalledTimes(2);
  w.dispose();
});
it('recovers a committed operation through GET, including renewed authorization', async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(response({}, 403))
    .mockResolvedValueOnce(response({ receipt }));
  vi.stubGlobal('fetch', fetcher);
  const w = trialWriter();
  w.start(writerToken, intent);
  await settle();
  expect(w.snapshot().kind).toBe('denied');
  await w.recover(`lame_trial_${'d'.repeat(64)}`);
  expect(w.snapshot().kind).toBe('accepted');
  expect(fetcher.mock.calls[1][0]).toBe(
    `/api/v1/platform/trial-operations/${id}`,
  );
  expect(fetcher.mock.calls[1][1].method).toBe('GET');
  expect(fetcher.mock.calls[1][1].body).toBeUndefined();
  w.dispose();
});
it('mismatched receipts and uncertain conflicts cannot be reset into a new operation', async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(response({ ...receipt, business_id: id }))
    .mockResolvedValueOnce(response({ code: 'TRIAL_OPERATION_CONFLICT' }, 409));
  vi.stubGlobal('fetch', fetcher);
  const w = trialWriter();
  w.start(writerToken, intent);
  await settle();
  expect(w.snapshot().kind).toBe('unknown');
  await w.retry();
  w.reset();
  expect(w.snapshot().kind).toBe('unknown');
  expect(w.snapshot().intent?.operation_id).toBe(id);
  w.dispose();
});
it('renders trial history as independent metadata with escaped operator reason', () => {
  const html = renderToStaticMarkup(<TrialHistory page={page} />);
  expect(html).toContain('Trial berjalan');
  expect(html).toContain('Riwayat trial');
  expect(html).toContain('&lt;script&gt;');
  expect(html).not.toContain('<script>');
  expect(html).not.toContain('Terapkan');
});
