import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  AccessDenied,
  directorySession,
  loadDirectory,
  type Page,
  lifecycleLabels,
  type LifecycleStatus,
} from './directory';
import { TenantDirectory } from './TenantDirectory';
import { DirectoryResult, TenantDetails } from './DirectoryPresentation';

const token = `lame_platform_${'a'.repeat(64)}`;
const page: Page = {
  tenants: [
    {
      id: '00000000-0000-4000-8000-000000000001',
      name: '<script>unsafe</script>',
      timezone: 'Asia/Makassar',
      created_at: '2026-01-01T00:00:00Z',
      lifecycle: {
        status: 'UNSET',
        revision: 1,
        recorded_at: '2026-10-27T00:00:00Z',
        origin: 'MIGRATION_000016',
      },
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
          tenants: [
            {
              ...page.tenants[0],
              balance: 999,
              token: 'hidden',
              lifecycle: {
                ...page.tenants[0].lifecycle,
                approval_reference: 'private',
              },
            },
          ],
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
      '',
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
    expect(html).toContain('<table');
    expect(html).toContain('Belum ditetapkan');
    const detail = renderToStaticMarkup(
      <TenantDetails tenant={page.tenants[0]} />,
    );
    expect(detail).toContain(page.tenants[0].id);
    expect(detail).toContain('Belum ditetapkan (UNSET)');
    expect(detail).toContain('Migrasi awal lifecycle');
    expect(detail).toContain('&lt;script&gt;unsafe&lt;/script&gt;');
    expect(detail).not.toContain('<script>');
    expect(html).not.toContain('Rp');
    const login = renderToStaticMarkup(<TenantDirectory />);
    expect(login).toContain('type="password"');
    expect(login).not.toContain(token);
  });
});

describe('lifecycle status foundation', () => {
  it('filters with exact status and rejects missing/unknown lifecycle evidence', async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify(page)));
    vi.stubGlobal('fetch', fetcher);
    await loadDirectory(token, '', '', new AbortController().signal, 'UNSET');
    expect(fetcher).toHaveBeenCalledWith(
      '/api/v1/platform/tenants?q=&limit=25&status=UNSET',
      expect.anything(),
    );
    for (const lifecycle of [
      undefined,
      { ...page.tenants[0].lifecycle, status: 'UNKNOWN' },
      { ...page.tenants[0].lifecycle, origin: 'operator-secret' },
      { ...page.tenants[0].lifecycle, recorded_at: 'bad' },
      { ...page.tenants[0].lifecycle, revision: 0 },
    ]) {
      fetcher.mockResolvedValue(
        new Response(
          JSON.stringify({
            ...page,
            tenants: [{ ...page.tenants[0], lifecycle }],
          }),
        ),
      );
      await expect(
        loadDirectory(token, '', '', new AbortController().signal),
      ).rejects.toThrow('INVALID_RESPONSE');
    }
  });
  it('passes status through retry/session requests and cancels old filter responses', async () => {
    let resolveOld!: (page: Page) => void;
    const loader = vi
      .fn()
      .mockReturnValueOnce(
        new Promise<Page>((r) => {
          resolveOld = r;
        }),
      )
      .mockResolvedValue({ ...page, tenants: [] });
    const session = directorySession(token, loader);
    const old = session.load('', 'old-cursor', 'UNSET');
    await session.load('', '', 'ACTIVE');
    resolveOld(page);
    await old;
    expect(session.snapshot().page?.tenants).toEqual([]);
    expect(loader).toHaveBeenLastCalledWith(
      token,
      '',
      '',
      expect.any(AbortSignal),
      'ACTIVE',
    );
    session.clear();
  });
  it('renders each known label as read-only data, no transition controls or subscription claim', () => {
    for (const [status, label] of Object.entries(lifecycleLabels)) {
      const html = renderToStaticMarkup(
        <DirectoryResult
          state={{
            kind: 'ready',
            page: {
              ...page,
              tenants: [
                {
                  ...page.tenants[0],
                  lifecycle: {
                    ...page.tenants[0].lifecycle,
                    status: status as LifecycleStatus,
                    origin: 'BUSINESS_CREATED',
                  },
                },
              ],
            },
          }}
        />,
      );
      expect(html).toContain(label);
      const detail = renderToStaticMarkup(
        <TenantDetails
          tenant={{
            ...page.tenants[0],
            lifecycle: {
              ...page.tenants[0].lifecycle,
              status: status as LifecycleStatus,
              origin: 'BUSINESS_CREATED',
            },
          }}
        />,
      );
      expect(detail).toContain('Pembuatan usaha');
      expect(detail).toContain('bukan persetujuan operator');
      // Row buttons only open identity details; the detail contains no writes.
      expect(detail).not.toContain('<button');
      expect(html).not.toMatch(
        />(Aktifkan|Tangguhkan|Tutup usaha|Hapus usaha)</,
      );
      expect(html).not.toContain('trial');
    }
  });
});
