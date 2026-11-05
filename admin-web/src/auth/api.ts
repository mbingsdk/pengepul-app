export type Account = {
  id: string;
  kind: 'PLATFORM_OWNER' | 'TENANT';
  name: string;
  email: string;
  phone: string;
  email_verified: boolean;
  phone_verified: boolean;
  permissions: string[];
};
export type Session = {
  account: Account;
  session_id: string;
  expires_at: string;
  csrf: string;
};
export class AuthError extends Error {
  constructor(public code: string) {
    super(code);
  }
}
export async function authRequest<T>(
  path: string,
  body?: unknown,
  csrf?: string,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(`/api/v1/auth/${path}`, {
    method: body === undefined ? 'GET' : 'POST',
    credentials: 'same-origin',
    cache: 'no-store',
    signal,
    headers:
      body === undefined
        ? {}
        : {
            'Content-Type': 'application/json',
            ...(csrf ? { 'X-CSRF-Token': csrf } : {}),
          },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  });
  const result: unknown = await response.json();
  if (!response.ok)
    throw new AuthError(
      typeof result === 'object' && result !== null && 'code' in result
        ? String(result.code)
        : 'AUTH_UNAVAILABLE',
    );
  return result as T;
}
export function authMessage(error: unknown): string {
  if (error instanceof AuthError) {
    if (error.code === 'STEP_UP_REQUIRED')
      return 'Verifikasi tindakan terlebih dahulu; kode berlaku 5 menit.';
    if (error.code === 'CONFLICT')
      return 'Data atau hasil operasi tidak cocok. Periksa catatan yang sudah ada; jangan membuat pengganti.';
    if (error.code === 'ACCESS_REQUIRED')
      return 'Tidak dapat memverifikasi akses. Periksa data masuk atau masuk kembali.';
    if (error.code === 'TRY_LATER')
      return 'Terlalu banyak percobaan. Coba lagi setelah 10 menit.';
    if (error.code === 'DELIVERY_BLOCKED')
      return 'Pengiriman verifikasi belum tersedia. Hubungi pengelola.';
    if (error.code === 'INVALID_REQUEST')
      return 'Periksa kembali data yang diisi.';
  }
  return 'Belum dapat terhubung. Coba kembali.';
}
