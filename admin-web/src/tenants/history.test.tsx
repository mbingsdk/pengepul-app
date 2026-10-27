import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { historySession, loadHistory, type HistoryPage } from './history';
import { AccessDenied } from './readSession';
import { HistoryResult } from './LifecycleHistory';

const token = `lame_platform_${'a'.repeat(64)}`;
const businessId = '00000000-0000-4000-8000-000000000001';
const page: HistoryPage = {
  business_id: businessId,
  events: [
    {
      status: 'UNSET',
      revision: 1,
      recorded_at: '2026-10-27T01:00:00Z',
      origin: 'BUSINESS_CREATED',
    },
  ],
  observed_at: '2026-10-27T02:00:00Z',
  access_expires_at: '2026-10-27T02:01:00Z',
};
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('lifecycle history transport', () => {
  it('uses an independent bearer, tenant path, cursor, no storage; projects only recorded evidence', async () => {
    const fetcher = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          ...page,
          credential: 'private',
          events: [
            { ...page.events[0], approver: 'private', reason: 'private' },
          ],
        }),
      ),
    );
    vi.stubGlobal('fetch', fetcher);
    const signal = new AbortController().signal;
    await expect(loadHistory(token, businessId, '', signal)).resolves.toEqual({
      ...page,
      next_cursor: undefined,
    });
    expect(fetcher).toHaveBeenCalledWith(
      `/api/v1/platform/tenants/${businessId}/lifecycle-history?limit=25`,
      expect.objectContaining({
        signal,
        cache: 'no-store',
        credentials: 'omit',
        redirect: 'error',
        headers: {
          Authorization: `Bearer ${token}`,
          Accept: 'application/json',
        },
      }),
    );
    fetcher.mockResolvedValue(
      new Response(JSON.stringify({ ...page, events: [] })),
    );
    await expect(
      loadHistory(token, businessId, 'cursor', signal),
    ).resolves.toEqual({ ...page, events: [], next_cursor: undefined });
    expect(fetcher.mock.lastCall?.[0]).toContain('&cursor=cursor');
  });
  it('rejects tenant tokens and unsafe/foreign/missing/unknown responses', async () => {
    const fetcher = vi.fn();
    vi.stubGlobal('fetch', fetcher);
    await expect(
      loadHistory('tenant', businessId, '', new AbortController().signal),
    ).rejects.toBeInstanceOf(AccessDenied);
    expect(fetcher).not.toHaveBeenCalled();
    for (const raw of [
      { ...page, business_id: '00000000-0000-4000-8000-000000000002' },
      { ...page, events: [] },
      { ...page, events: [page.events[0], page.events[0]] },
      { ...page, events: [{ ...page.events[0], status: 'ACTIVE' }] },
      { ...page, events: [{ ...page.events[0], origin: 'OPERATOR_APPROVAL' }] },
      { ...page, events: [{ ...page.events[0], recorded_at: 'bad' }] },
      { ...page, events: [{ ...page.events[0], revision: 2 }] },
      { ...page, access_expires_at: page.observed_at },
      { ...page, next_cursor: 'same' },
    ]) {
      fetcher.mockResolvedValue(new Response(JSON.stringify(raw)));
      await expect(
        loadHistory(
          token,
          businessId,
          'next_cursor' in raw ? 'same' : '',
          new AbortController().signal,
        ),
      ).rejects.toThrow('INVALID_RESPONSE');
    }
  });
  it('sanitizes failures and identifies revoked/expired access', async () => {
    for (const code of [401, 403, 404, 503]) {
      vi.stubGlobal(
        'fetch',
        vi
          .fn()
          .mockResolvedValue(
            new Response('private sql credential', { status: code }),
          ),
      );
      const result = loadHistory(
        token,
        businessId,
        '',
        new AbortController().signal,
      );
      await expect(result).rejects.not.toThrow('private');
      if (code === 401 || code === 403)
        await expect(result).rejects.toBeInstanceOf(AccessDenied);
    }
  });
});

describe('history session isolation', () => {
  it('clears failed/denied/expired pages and aborts late responses after closing the panel', async () => {
    vi.useFakeTimers();
    const loader = vi.fn().mockResolvedValue(page);
    const session = historySession(token, businessId, loader);
    await session.load('');
    expect(session.snapshot().page).toEqual(page);
    loader.mockRejectedValue(new Error('offline'));
    const pending = session.load('');
    expect(session.snapshot()).toEqual({ kind: 'loading' });
    await pending;
    expect(session.snapshot()).toEqual({ kind: 'error' });
    loader.mockRejectedValue(new AccessDenied());
    await session.load('');
    expect(session.snapshot()).toEqual({ kind: 'denied' });
    loader.mockResolvedValue(page);
    await session.load('');
    vi.advanceTimersByTime(60000);
    expect(session.snapshot()).toEqual({ kind: 'denied' });
    let finish!: (p: HistoryPage) => void;
    loader.mockImplementation(
      () =>
        new Promise<HistoryPage>((resolve) => {
          finish = resolve;
        }),
    );
    const late = session.load('next');
    const signal = loader.mock.lastCall?.[3] as AbortSignal;
    session.clear();
    expect(signal.aborted).toBe(true);
    finish(page);
    await late;
    expect(session.snapshot()).toEqual({ kind: 'idle' });
  });
  it('never flashes a history response that expired in transit', async () => {
    vi.useFakeTimers({ toFake: ['performance', 'setTimeout', 'clearTimeout'] });
    let finish!: (p: HistoryPage) => void;
    const session = historySession(
      token,
      businessId,
      () =>
        new Promise<HistoryPage>((r) => {
          finish = r;
        }),
    );
    const states: string[] = [];
    session.subscribe(() => states.push(session.snapshot().kind));
    const pending = session.load('');
    vi.advanceTimersByTime(60001);
    finish(page);
    await pending;
    expect(session.snapshot()).toEqual({ kind: 'denied' });
    expect(states).not.toContain('ready');
    session.clear();
  });
});

it('renders real baseline provenance/time, no invented actor; hides history in every non-ready state', () => {
  const html = renderToStaticMarkup(
    <HistoryResult state={{ kind: 'ready', page }} />,
  );
  expect(html).toContain('Riwayat lifecycle');
  expect(html).toContain('Belum ditetapkan');
  expect(html).toContain('Usaha dibuat');
  expect(html).toContain(`dateTime="${page.events[0].recorded_at}"`);
  expect(html).toContain('Dicatat sistem');
  expect(html).not.toContain('Aktif');
  expect(html).not.toContain('Disetujui oleh');
  for (const kind of ['idle', 'loading', 'error', 'denied'] as const) {
    const state = renderToStaticMarkup(
      <HistoryResult state={{ kind, page }} />,
    );
    expect(state).not.toContain(page.events[0].recorded_at);
    expect(state).not.toContain('Usaha dibuat');
  }
});
