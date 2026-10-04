import { afterEach, describe, expect, it, vi } from 'vitest';
import { getHealth } from './api';

afterEach(() => vi.unstubAllGlobals());

describe('health client', () => {
  it('decodes a healthy response and propagates cancellation', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(new Response('{"status":"ok"}'));
    vi.stubGlobal('fetch', fetchMock);
    const signal = new AbortController().signal;
    await expect(getHealth(signal)).resolves.toEqual({ status: 'ok' });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/healthz',
      expect.objectContaining({ signal }),
    );
  });
  it('does not surface backend error details', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(new Response('private detail', { status: 503 })),
    );
    await expect(getHealth()).rejects.toThrow('Layanan belum tersedia.');
  });
  it('rejects an unexpected successful payload', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(new Response('{"status":"unknown"}')),
    );
    await expect(getHealth()).rejects.toThrow(
      'Respons layanan tidak dikenali.',
    );
  });
});
