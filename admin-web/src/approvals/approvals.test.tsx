import { afterEach, describe, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  approvalFetch,
  approvalScopes,
  approvalsSession,
  parseApprovalPage,
  type ApprovalPage,
  type Intent,
  type Receipt,
} from './api';
import { approvalWriter } from './writer';
import { ProposalEvidence, WriteOutcome } from './Approvals';
import { AccessDenied } from '../tenants/readSession';
const id = '00000000-0000-4000-8000-000000000001';
const business = '00000000-0000-4000-8000-000000000002';
const principal = '00000000-0000-4000-8000-000000000003';
const grant = '00000000-0000-4000-8000-000000000004';
const reviewer = '00000000-0000-4000-8000-000000000005';
const token = `lame_approval_${'a'.repeat(64)}`;
const page: ApprovalPage = {
  grant_id: grant,
  principal_id: principal,
  scope: approvalScopes.propose,
  observed_at: '2026-10-28T00:00:00Z',
  access_expires_at: '2026-10-28T01:00:00Z',
  execution_enabled: false,
  proposals: [
    {
      id,
      business_id: business,
      business_name: '<script>unsafe</script>',
      proposer_id: principal,
      proposer_name: 'Pengusul',
      target_status: 'ACTIVE',
      expected_revision: 1,
      reason: 'Review verified identity',
      expires_at: '2026-10-28T00:30:00Z',
      recorded_at: '2026-10-28T00:00:00Z',
      digest: 'b'.repeat(64),
      state: 'PENDING',
      can_decide: false,
    },
  ],
};
const intent: Intent = {
  proposalId: '',
  body: {
    operation_id: id,
    business_id: business,
    target_status: 'ACTIVE',
    expected_revision: 1,
    reason: 'Reviewed',
    expires_at: '2026-10-28T00:30:00Z',
  },
};
const receipt: Receipt = {
  operation_id: id,
  proposal_id: id,
  business_id: business,
  principal_id: principal,
  grant_id: grant,
  kind: 'PROPOSE',
  request_digest: 'c'.repeat(64),
  recorded_at: '2026-10-28T00:00:00Z',
  execution_enabled: false,
};
const identity = { principal_id: principal, grant_id: grant };
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('approval authority and projection', () => {
  it('rejects directory tokens before network; no persistent browser credential is used', async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify(page)));
    vi.stubGlobal('fetch', fetcher);
    await expect(
      approvalFetch(
        `lame_platform_${'a'.repeat(64)}`,
        '/api/v1/platform/approvals',
        new AbortController().signal,
      ),
    ).rejects.toBeInstanceOf(AccessDenied);
    expect(fetcher).not.toHaveBeenCalled();
    const session = approvalsSession(token);
    await session.load('cursor', business);
    expect(session.snapshot().kind).toBe('ready');
    expect(fetcher).toHaveBeenCalledWith(
      `/api/v1/platform/approvals?limit=25&cursor=cursor&business_id=${business}`,
      expect.objectContaining({
        cache: 'no-store',
        credentials: 'omit',
        redirect: 'error',
        headers: {
          Authorization: `Bearer ${token}`,
          Accept: 'application/json',
        },
      }),
    );
    session.clear();
  });
  it('fails closed on scope/actor mismatch, unknown states, self approval and execution claims', () => {
    for (const bad of [
      { ...page, scope: 'platform.tenants.read' },
      { ...page, principal_id: reviewer },
      { ...page, execution_enabled: true },
      { ...page, proposals: [{ ...page.proposals[0], state: 'UNKNOWN' }] },
      {
        ...page,
        scope: approvalScopes.decide,
        proposals: [{ ...page.proposals[0], can_decide: true }],
      },
      { ...page, proposals: [{ ...page.proposals[0], state: 'APPROVED' }] },
    ])
      expect(() => parseApprovalPage(bad)).toThrow('INVALID_RESPONSE');
    const safe = parseApprovalPage({
      ...page,
      credential: 'hidden',
      proposals: [{ ...page.proposals[0], verification_reference: 'private' }],
    });
    expect(JSON.stringify(safe)).not.toMatch(/hidden|private/);
  });
  it('clears approval evidence on grant expiry and stale responses after panel close', async () => {
    vi.useFakeTimers();
    let resolve!: (v: Response) => void;
    const fetcher = vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify(page)));
    vi.stubGlobal('fetch', fetcher);
    const session = approvalsSession(token);
    await session.load('');
    expect(session.snapshot().kind).toBe('ready');
    vi.advanceTimersByTime(3600000);
    expect(session.snapshot()).toEqual({ kind: 'denied' });
    fetcher.mockImplementation(
      () =>
        new Promise<Response>((r) => {
          resolve = r;
        }),
    );
    const pending = session.load('');
    session.clear();
    resolve(new Response(JSON.stringify(page)));
    await pending;
    expect(session.snapshot()).toEqual({ kind: 'idle' });
  });
});

describe('immutable web operation intent', () => {
  it('double click captures one operation and replay sends identical serialized bytes', async () => {
    const fetcher = vi
      .fn()
      .mockRejectedValueOnce(new Error('response lost'))
      .mockResolvedValue(new Response(JSON.stringify(receipt)));
    vi.stubGlobal('fetch', fetcher);
    const writer = approvalWriter(token, identity);
    const factory = vi.fn(() => intent);
    writer.start(factory);
    writer.start(factory);
    expect(factory).toHaveBeenCalledTimes(1);
    await vi.waitFor(() => expect(writer.snapshot().kind).toBe('unknown'));
    writer.reset();
    expect(writer.snapshot().kind).toBe('unknown');
    await writer.retry();
    expect(writer.snapshot().kind).toBe('accepted');
    expect(fetcher.mock.calls[0][1].body).toBe(fetcher.mock.calls[1][1].body);
    expect(writer.snapshot().receipt).toEqual(receipt);
    writer.dispose();
  });
  it('recovers lost responses through GET without generating another write', async () => {
    const fetcher = vi
      .fn()
      .mockRejectedValueOnce(new Error('lost'))
      .mockResolvedValue(new Response(JSON.stringify({ receipt })));
    vi.stubGlobal('fetch', fetcher);
    const writer = approvalWriter(token, identity);
    writer.start(() => intent);
    await vi.waitFor(() => expect(writer.snapshot().kind).toBe('unknown'));
    await writer.recover();
    expect(writer.snapshot().kind).toBe('accepted');
    expect(fetcher.mock.calls[1][0]).toBe(
      `/api/v1/platform/approval-operations/${id}`,
    );
    expect(fetcher.mock.calls[1][1].method).toBe('GET');
    writer.dispose();
  });
  it('never accepts mismatched receipt or revocation as success', async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ ...receipt, principal_id: reviewer })),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({ code: 'PLATFORM_APPROVAL_ACCESS_REQUIRED' }),
          { status: 403 },
        ),
      );
    vi.stubGlobal('fetch', fetcher);
    const writer = approvalWriter(token, identity);
    writer.start(() => intent);
    await vi.waitFor(() => expect(writer.snapshot().kind).toBe('unknown'));
    expect(writer.snapshot().receipt).toBeUndefined();
    await writer.retry();
    expect(writer.snapshot().kind).toBe('denied');
    expect(writer.snapshot().receipt).toBeUndefined();
    writer.dispose();
  });
  it('retains rejection for inspection and does not auto-submit a replacement', async () => {
    const fetcher = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: 'APPROVAL_NOT_PENDING' }), {
        status: 409,
      }),
    );
    vi.stubGlobal('fetch', fetcher);
    const writer = approvalWriter(token, identity);
    writer.start(() => intent);
    await vi.waitFor(() => expect(writer.snapshot().kind).toBe('rejected'));
    expect(writer.snapshot().intent).toEqual(intent);
    expect(fetcher).toHaveBeenCalledTimes(1);
    writer.dispose();
  });
});
it('shows escaped source evidence and recorded-only receipts, never tenant activation', () => {
  const html = renderToStaticMarkup(
    <ProposalEvidence proposal={page.proposals[0]} />,
  );
  expect(html).toContain('&lt;script&gt;unsafe&lt;/script&gt;');
  expect(html).not.toContain('<script>');
  expect(html).toContain('Tidak ada perubahan status tenant');
  expect(html).toContain('Menunggu keputusan');
  const result = renderToStaticMarkup(
    <WriteOutcome
      state={{ kind: 'accepted', intent, receipt }}
      onRetry={() => {}}
      onRecover={() => {}}
      onDone={() => {}}
    />,
  );
  expect(result).toContain('Diterima server, belum diterapkan');
  expect(result).toContain(id);
  expect(result).not.toContain('Tenant diaktifkan');
});
