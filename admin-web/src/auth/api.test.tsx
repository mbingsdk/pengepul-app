import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { MemoryRouter } from 'react-router-dom';
import { authRequest, AuthError, authMessage, type Session } from './api';
import { Profile, Recovery } from './ContactForms';
afterEach(() => vi.unstubAllGlobals());
describe('account session transport', () => {
  it('uses an HttpOnly cookie transport and explicit CSRF, never a pilot bearer', async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValue(new Response('{"logged_out":true}'));
    vi.stubGlobal('fetch', fetcher);
    await authRequest('logout', {}, 'fixture-csrf');
    expect(fetcher).toHaveBeenCalledWith(
      '/api/v1/auth/logout',
      expect.objectContaining({
        credentials: 'same-origin',
        cache: 'no-store',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': 'fixture-csrf',
        },
        body: '{}',
      }),
    );
    expect(JSON.stringify(fetcher.mock.calls)).not.toContain('Authorization');
  });
  it('rejects unauthorized data and maps generic credential/rate-limit failures', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          new Response('{"code":"ACCESS_REQUIRED"}', { status: 401 }),
        ),
    );
    await expect(authRequest('session')).rejects.toBeInstanceOf(AuthError);
    expect(authMessage(new AuthError('ACCESS_REQUIRED'))).not.toContain(
      'Email tidak terdaftar',
    );
    expect(authMessage(new AuthError('TRY_LATER'))).toContain('10 menit');
  });
  it('retains pending contact facts and does not invent module permission', () => {
    const session: Session = {
      session_id: 'test',
      csrf: 'not-rendered',
      expires_at: '2026-11-05T00:00:00Z',
      account: {
        id: 'test',
        kind: 'PLATFORM_OWNER',
        name: 'Owner',
        email: 'owner@example.test',
        phone: '+628123456789',
        email_verified: false,
        phone_verified: false,
        permissions: ['platform.tenants.read'],
      },
    };
    const html = renderToStaticMarkup(
      <Profile session={session} onSession={() => {}} onLogout={() => {}} />,
    );
    expect(html).toContain('Belum diverifikasi');
    expect(html).not.toContain(session.csrf);
    expect(html).not.toContain('finance.read');
    expect(html).not.toContain('Ubah nomor HP');
  });
  it('recovery requires verified email and has no automatic session or token form', () => {
    const html = renderToStaticMarkup(
      <MemoryRouter>
        <Recovery />
      </MemoryRouter>,
    );
    expect(html).toContain('email yang sudah diverifikasi');
    expect(html).not.toContain('bearer');
  });
});
