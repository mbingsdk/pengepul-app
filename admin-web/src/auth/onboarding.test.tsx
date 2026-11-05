import { afterEach, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { MemoryRouter } from 'react-router-dom';
import { OnboardingCommand } from './onboarding-command';
import { CreateBusiness } from './Onboarding';
import type { Session } from './api';

afterEach(() => vi.unstubAllGlobals());
function memory() {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => {
      data.set(k, v);
    },
    removeItem: (k: string) => {
      data.delete(k);
    },
  };
}
it('double tap shares one send; response loss retains exact payload and operation ID', async () => {
  const storage = memory();
  let fail: (e: Error) => void = () => {};
  const fetcher = vi
    .fn()
    .mockImplementationOnce(
      () =>
        new Promise((_resolve, reject) => {
          fail = reject;
        }),
    )
    .mockResolvedValueOnce(new Response('{"status":"INVITED"}'));
  vi.stubGlobal('fetch', fetcher);
  const command = new OnboardingCommand('actor:create', storage);
  const one = command.send('platform/tenants', { name: 'original' }, 'csrf');
  const two = command.send('platform/tenants', { name: 'changed' }, 'csrf');
  expect(one).toBe(two);
  expect(fetcher).toHaveBeenCalledTimes(1);
  fail(new Error('response lost'));
  await expect(one).rejects.toThrow('response lost');
  await command.send('platform/tenants', { name: 'changed' }, 'csrf');
  expect(fetcher.mock.calls[0][1].body).toBe(fetcher.mock.calls[1][1].body);
  expect(JSON.parse(fetcher.mock.calls[1][1].body).operation_id).toBe(
    command.id,
  );
  const reloaded = new OnboardingCommand('actor:create', storage);
  expect(reloaded.id).toBe(command.id);
  expect([...storage.data.values()]).toEqual([command.id]);
});
it('reload recovers an actor-scoped receipt without posting a replacement', async () => {
  const storage = memory();
  const command = new OnboardingCommand('actor:create', storage);
  const fetcher = vi
    .fn()
    .mockResolvedValue(
      new Response(
        JSON.stringify({ operation_id: command.id, status: 'INVITED' }),
      ),
    );
  vi.stubGlobal('fetch', fetcher);
  expect((await command.recover())?.operation_id).toBe(command.id);
  expect(fetcher.mock.calls[0][1].method).toBe('GET');
  command.complete();
  expect(storage.data.size).toBe(0);
});
it('create requires both independent permissions and renders explicit confirmation', () => {
  const session: Session = {
    session_id: 's',
    csrf: 'private-csrf',
    expires_at: '2026-11-05T00:00:00Z',
    account: {
      id: 'a',
      kind: 'PLATFORM_OWNER',
      name: 'Owner',
      email: 'owner@example.test',
      phone: '+628123456789',
      email_verified: true,
      phone_verified: true,
      permissions: ['platform.tenants.create'],
    },
  };
  const render = () =>
    renderToStaticMarkup(
      <MemoryRouter>
        <CreateBusiness session={session} onCreated={() => {}} />
      </MemoryRouter>,
    );
  expect(render()).toContain('Akses membuat usaha belum tersedia');
  session.account.permissions.push('platform.owners.invite');
  expect(render()).toContain('Saya mengonfirmasi identitas usaha');
  expect(render()).toContain('Verifikasi tindakan');
  expect(render()).not.toContain('private-csrf');
});
