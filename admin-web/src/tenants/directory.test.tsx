import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  AccessDenied,
  directorySession,
  loadDirectory,
  type Page,
} from './directory';
import { DirectoryResult, TenantDirectory } from './TenantDirectory';

const token = `lame_platform_${'a'.repeat(64)}`;
const page: Page = {
  tenants: [
    {
      id: '00000000-0000-4000-8000-000000000001',
      name: '<script>unsafe</script>',
      timezone: 'Asia/Makassar',
      created_at: '2026-01-01T00:00:00Z',
    },
  ],
  observed_at: '2026-10-27T00:00:00Z',
  access_expires_at: '2026-10-27T00:01:00Z',
  next_cursor: 'cursor',
};
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('directory transport', () => {
  it('uses same origin, independent bearer and filter/cursor; projects only identity', async () => {
    const fetcher = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          ...page,
          secret: 'hidden',
          tenants: [{ ...page.tenants[0], balance: 999, token: 'hidden' }],
        }),
      ),
    );
    vi.stubGlobal('fetch', fetcher);
    const signal = new AbortController().signal;
    await expect(
      loadDirectory(token, 'Usaha &', 'cursor', signal),
    ).resolves.toEqual(page);
    expect(fetcher).toHaveBeenCalledWith(
      '/api/v1/platform/tenants?q=Usaha+%26&limit=25&cursor=cursor',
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
  });
  it('rejects tenant credential before network and hides private errors', async () => {
    const fetcher = vi.fn();
    vi.stubGlobal('fetch', fetcher);
    await expect(
      loadDirectory('tenant', '', '', new AbortController().signal),
    ).rejects.toBeInstanceOf(AccessDenied);
    expect(fetcher).not.toHaveBeenCalled();
    for (const code of [401, 403, 503]) {
      fetcher.mockResolvedValue(
        new Response('private sql/token', { status: code }),
      );
      await expect(
        loadDirectory(token, '', '', new AbortController().signal),
      ).rejects.not.toThrow('private');
    }
  });
  it('fails closed on invalid or expired successful responses', async () => {
    for (const bad of [
      { ...page, tenants: [{}] },
      { ...page, tenants: [page.tenants[0], page.tenants[0]] },
      { ...page, access_expires_at: page.observed_at },
      { ...page, observed_at: 'bad' },
    ]) {
      vi.stubGlobal(
        'fetch',
        vi.fn().mockResolvedValue(new Response(JSON.stringify(bad))),
      );
      await expect(
        loadDirectory(token, '', '', new AbortController().signal),
      ).rejects.toThrow('INVALID_RESPONSE');
    }
  });
});

describe('memory-only session lifecycle', () => {
  it('never publishes a response whose access expires in transit', async () => {
    vi.useFakeTimers({ toFake: ['performance', 'setTimeout', 'clearTimeout'] });
    let resolve!: (p: Page) => void;
    const session = directorySession(
      token,
      () =>
        new Promise<Page>((done) => {
          resolve = done;
        }),
    );
    const states: string[] = [];
    session.subscribe(() => states.push(session.snapshot().kind));
    const pending = session.load('', '');
    vi.advanceTimersByTime(60001);
    resolve(page);
    await pending;
    expect(session.snapshot()).toEqual({ kind: 'denied' });
    expect(states).not.toContain('ready');
    session.clear();
  });
  it('clears old data on loading, error, access denial and local expiry', async () => {
    vi.useFakeTimers();
    const loader = vi.fn().mockResolvedValue(page);
    const session = directorySession(token, loader);
    await session.load('', '');
    expect(session.snapshot().page).toEqual(page);
    loader.mockRejectedValue(new Error('offline'));
    const failed = session.load('', '');
    expect(session.snapshot()).toEqual({ kind: 'loading' });
    await failed;
    expect(session.snapshot()).toEqual({ kind: 'error' });
    loader.mockRejectedValue(new AccessDenied());
    await session.load('', '');
    expect(session.snapshot()).toEqual({ kind: 'denied' });
    loader.mockResolvedValue(page);
    await session.load('', '');
    vi.advanceTimersByTime(60000);
    expect(session.snapshot()).toEqual({ kind: 'denied' });
    session.clear();
  });
  it('aborts requests and ignores stale responses after new search or logout', async () => {
    let resolveOld!: (p: Page) => void;
    const old = new Promise<Page>((resolve) => {
      resolveOld = resolve;
    });
    const loader = vi.fn().mockReturnValueOnce(old).mockResolvedValue(page);
    const session = directorySession(token, loader);
    const pending = session.load('old', '');
    const signal = loader.mock.calls[0][3] as AbortSignal;
    await session.load('new', 'next');
    expect(signal.aborted).toBe(true);
    session.clear();
    resolveOld(page);
    await pending;
    expect(session.snapshot()).toEqual({ kind: 'idle' });
    expect(loader).toHaveBeenLastCalledWith(
      token,
      'new',
      'next',
      expect.any(AbortSignal),
    );
  });
});

describe('Indonesian UI states', () => {
  it('renders loading, empty, error and denied without stale identities', () => {
    for (const [kind, text] of [
      ['loading', 'Memuat'],
      ['error', 'belum dapat dimuat'],
      ['denied', 'Akses ditolak'],
    ] as const) {
      const html = renderToStaticMarkup(
        <DirectoryResult state={{ kind, page }} />,
      );
      expect(html).toContain(text);
      expect(html).not.toContain('unsafe');
    }
    expect(
      renderToStaticMarkup(
        <DirectoryResult
          state={{ kind: 'ready', page: { ...page, tenants: [] } }}
        />,
      ),
    ).toContain('Tidak ada usaha ditemukan');
  });
  it('escapes tenant content, shows actual identity, no invented status/balances; login is private', () => {
    const html = renderToStaticMarkup(
      <DirectoryResult state={{ kind: 'ready', page }} />,
    );
    expect(html).toContain('&lt;script&gt;unsafe&lt;/script&gt;');
    expect(html).not.toContain('<script>');
    expect(html).toContain(page.tenants[0].id);
    expect(html).toContain('Belum tersedia dalam data usaha');
    expect(html).not.toContain('Rp');
    const login = renderToStaticMarkup(<TenantDirectory />);
    expect(login).toContain('type="password"');
    expect(login).not.toContain(token);
  });
});
