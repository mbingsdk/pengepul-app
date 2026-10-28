import { afterEach, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { PreflightEvidence } from './PreflightPanel';
import {
  parsePreflight,
  preflightLabels,
  preflightSession,
  type PreflightIdentity,
  type PreflightReport,
} from './preflight';
const identity: PreflightIdentity = {
  proposal_id: '00000000-0000-4000-8000-000000000001',
  business_id: '00000000-0000-4000-8000-000000000002',
  principal_id: '00000000-0000-4000-8000-000000000003',
  grant_id: '00000000-0000-4000-8000-000000000004',
  target_status: 'ACTIVE',
};
const token = `lame_approval_${'a'.repeat(64)}`;
const report: PreflightReport = {
  ...identity,
  status: 'BLOCKED',
  execution_enabled: false,
  observed_at: '2026-10-28T00:00:00Z',
  access_expires_at: '2026-10-28T01:00:00Z',
  checks: Object.keys(preflightLabels)
    .filter((code) => code !== 'CLOSURE_OBLIGATIONS')
    .map((code) => ({
      code: code as keyof typeof preflightLabels,
      status:
        code === 'EXECUTION_GATE'
          ? 'BLOCKED'
          : [
                'ENFORCEMENT_POLICY',
                'OFFLINE_RECOVERY_READINESS',
                'ROLLOUT_ROLLBACK_READINESS',
              ].includes(code)
            ? 'UNKNOWN'
            : 'PASS',
    })),
};
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
it('requires all conservative checks and rejects READY, unknown codes and foreign identities', () => {
  expect(
    parsePreflight({ ...report, private_balance: 123 }, identity),
  ).not.toHaveProperty('private_balance');
  for (const changed of [
    { ...report, status: 'READY' },
    { ...report, execution_enabled: true },
    { ...report, business_id: identity.proposal_id },
    { ...report, grant_id: identity.principal_id },
    { ...report, checks: report.checks.slice(1) },
    {
      ...report,
      checks: report.checks.map((c) =>
        c.code === 'ENFORCEMENT_POLICY' ? { ...c, status: 'PASS' } : c,
      ),
    },
    { ...report, checks: [...report.checks.slice(1), report.checks[1]] },
  ])
    expect(() => parsePreflight(changed, identity)).toThrow();
  expect(() =>
    parsePreflight(report, { ...identity, target_status: 'CLOSED' }),
  ).toThrow();
});
it('uses only the approval GET endpoint and clears prior evidence on failure or revocation', async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(new Response(JSON.stringify(report)))
    .mockResolvedValueOnce(new Response('private', { status: 503 }))
    .mockResolvedValueOnce(new Response('{}', { status: 403 }));
  vi.stubGlobal('fetch', fetcher);
  const session = preflightSession(token, identity);
  await session.load();
  expect(session.snapshot().kind).toBe('ready');
  expect(fetcher).toHaveBeenCalledWith(
    `/api/v1/platform/approvals/${identity.proposal_id}/preflight`,
    expect.objectContaining({
      method: 'GET',
      cache: 'no-store',
      credentials: 'omit',
      body: undefined,
    }),
  );
  await session.load();
  expect(session.snapshot()).toEqual({ kind: 'error' });
  await session.load();
  expect(session.snapshot()).toEqual({ kind: 'denied' });
  session.clear();
});
it('cannot restore a closed panel from late responses, or retain expired observations', async () => {
  vi.useFakeTimers();
  let resolve!: (r: Response) => void;
  vi.stubGlobal(
    'fetch',
    vi.fn(
      () =>
        new Promise<Response>((r) => {
          resolve = r;
        }),
    ),
  );
  const session = preflightSession(token, identity);
  const pending = session.load();
  session.clear();
  resolve(new Response(JSON.stringify(report)));
  await pending;
  expect(session.snapshot().kind).toBe('idle');
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          ...report,
          access_expires_at: '2026-10-28T00:00:01Z',
        }),
      ),
    ),
  );
  await session.load();
  expect(session.snapshot().kind).toBe('ready');
  vi.advanceTimersByTime(1100);
  expect(session.snapshot()).toEqual({ kind: 'denied' });
  session.clear();
});
it('renders blocked and unknown checks without an apply action or invented readiness', () => {
  const html = renderToStaticMarkup(<PreflightEvidence report={report} />);
  expect(html).toContain('Belum dapat diterapkan');
  expect(html).toContain('Belum terverifikasi');
  expect(html).toContain('bukan izin mengubah akses usaha');
  expect(html).not.toContain('<button');
  expect(html).not.toContain('READY');
});
