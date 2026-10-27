import { AccessDenied, readSession } from '../tenants/readSession';

export const approvalScopes = {
  propose: 'platform.approvals.propose',
  decide: 'platform.approvals.decide',
} as const;
export type ApprovalScope =
  (typeof approvalScopes)[keyof typeof approvalScopes];
export const stateLabels = {
  PENDING: 'Menunggu keputusan',
  APPROVED: 'Disetujui, belum diterapkan',
  REJECTED: 'Ditolak',
  EXPIRED: 'Kedaluwarsa',
  REVOKED: 'Grant sumber dicabut',
  STALE: 'Revisi berubah',
} as const;
export type ApprovalState = keyof typeof stateLabels;
export type Decision = {
  operation_id: string;
  principal_id: string;
  principal_name: string;
  kind: 'APPROVE' | 'REJECT';
  reason: string;
  recorded_at: string;
};
export type Proposal = {
  id: string;
  business_id: string;
  business_name: string;
  proposer_id: string;
  proposer_name: string;
  target_status: 'ACTIVE' | 'SUSPENDED' | 'CLOSED';
  expected_revision: number;
  reason: string;
  expires_at: string;
  recorded_at: string;
  digest: string;
  state: ApprovalState;
  can_decide: boolean;
  decision?: Decision;
};
export type ApprovalPage = {
  grant_id: string;
  principal_id: string;
  scope: ApprovalScope;
  proposals: Proposal[];
  observed_at: string;
  access_expires_at: string;
  execution_enabled: false;
  next_cursor?: string;
};
export type Receipt = {
  operation_id: string;
  proposal_id: string;
  business_id: string;
  principal_id: string;
  grant_id: string;
  kind: 'PROPOSE' | 'APPROVE' | 'REJECT';
  request_digest: string;
  recorded_at: string;
  execution_enabled: false;
};
export type ProposalBody = {
  operation_id: string;
  business_id: string;
  target_status: Proposal['target_status'];
  expected_revision: number;
  reason: string;
  expires_at: string;
};
export type DecisionBody = {
  operation_id: string;
  business_id: string;
  decision: 'APPROVE' | 'REJECT';
  proposal_digest: string;
  reason: string;
};
export type Intent = { proposalId: string; body: ProposalBody | DecisionBody };
export const validApprovalToken = (v: string) =>
  /^lame_approval_[0-9a-f]{64}$/.test(v);
export const uuid = (v: unknown): v is string =>
  typeof v === 'string' &&
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(v) &&
  v !== '00000000-0000-0000-0000-000000000000';
const object = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === 'object';
const text = (v: unknown): v is string => typeof v === 'string';
const date = (v: unknown): v is string =>
  text(v) && Number.isFinite(Date.parse(v));
const digest = (v: unknown): v is string => text(v) && /^[0-9a-f]{64}$/.test(v);
export class ApprovalError extends Error {
  constructor(public code: string) {
    super(code);
  }
}
const codes = new Set([
  'INVALID_REQUEST',
  'APPROVAL_NOT_FOUND',
  'INDEPENDENT_APPROVER_REQUIRED',
  'STALE_LIFECYCLE_REVISION',
  'APPROVAL_OPERATION_CONFLICT',
  'APPROVAL_NOT_PENDING',
  'APPROVAL_CONFLICT',
]);
export async function approvalFetch(
  token: string,
  path: string,
  signal: AbortSignal,
  body?: string,
): Promise<unknown> {
  if (!validApprovalToken(token)) throw new AccessDenied();
  const response = await fetch(path, {
    signal,
    method: body === undefined ? 'GET' : 'POST',
    cache: 'no-store',
    credentials: 'omit',
    redirect: 'error',
    headers: {
      Authorization: `Bearer ${token}`,
      Accept: 'application/json',
      ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
    },
    body,
  });
  const raw: unknown = await response.json().catch(() => undefined);
  if (
    response.status === 401 ||
    (response.status === 403 &&
      (!object(raw) || raw.code !== 'INDEPENDENT_APPROVER_REQUIRED'))
  )
    throw new AccessDenied();
  if (!response.ok) {
    const code =
      object(raw) && text(raw.code) && codes.has(raw.code)
        ? raw.code
        : 'APPROVAL_UNAVAILABLE';
    throw new ApprovalError(code);
  }
  return raw;
}
export function parseApprovalPage(raw: unknown): ApprovalPage {
  if (
    !object(raw) ||
    !uuid(raw.grant_id) ||
    !uuid(raw.principal_id) ||
    (raw.scope !== approvalScopes.propose &&
      raw.scope !== approvalScopes.decide) ||
    raw.execution_enabled !== false ||
    !date(raw.observed_at) ||
    !date(raw.access_expires_at) ||
    Date.parse(raw.access_expires_at) <= Date.parse(raw.observed_at) ||
    !Array.isArray(raw.proposals) ||
    raw.proposals.length > 25 ||
    (raw.next_cursor !== undefined &&
      (!text(raw.next_cursor) ||
        !raw.next_cursor ||
        raw.next_cursor.length > 1024))
  )
    throw new Error('INVALID_RESPONSE');
  const proposals = raw.proposals.map((p: unknown): Proposal => {
    if (
      !object(p) ||
      !uuid(p.id) ||
      !uuid(p.business_id) ||
      !text(p.business_name) ||
      !uuid(p.proposer_id) ||
      !text(p.proposer_name) ||
      !['ACTIVE', 'SUSPENDED', 'CLOSED'].includes(String(p.target_status)) ||
      !Number.isSafeInteger(p.expected_revision) ||
      Number(p.expected_revision) < 1 ||
      !text(p.reason) ||
      !date(p.expires_at) ||
      !date(p.recorded_at) ||
      !digest(p.digest) ||
      !text(p.state) ||
      !Object.hasOwn(stateLabels, p.state) ||
      typeof p.can_decide !== 'boolean'
    )
      throw new Error('INVALID_RESPONSE');
    let decision: Decision | undefined;
    if (p.decision !== undefined) {
      const d = p.decision;
      if (
        !object(d) ||
        !uuid(d.operation_id) ||
        !uuid(d.principal_id) ||
        !text(d.principal_name) ||
        (d.kind !== 'APPROVE' && d.kind !== 'REJECT') ||
        !text(d.reason) ||
        !date(d.recorded_at) ||
        d.principal_id === p.proposer_id
      )
        throw new Error('INVALID_RESPONSE');
      decision = {
        operation_id: d.operation_id,
        principal_id: d.principal_id,
        principal_name: d.principal_name,
        kind: d.kind,
        reason: d.reason,
        recorded_at: d.recorded_at,
      };
    }
    if (
      (p.state === 'APPROVED' && decision?.kind !== 'APPROVE') ||
      (p.state === 'REJECTED' && decision?.kind !== 'REJECT') ||
      (p.state === 'PENDING' && decision)
    )
      throw new Error('INVALID_RESPONSE');
    if (
      raw.scope === approvalScopes.propose &&
      p.proposer_id !== raw.principal_id
    )
      throw new Error('INVALID_RESPONSE');
    if (
      p.can_decide &&
      (raw.scope !== approvalScopes.decide ||
        p.proposer_id === raw.principal_id ||
        p.state !== 'PENDING' ||
        decision)
    )
      throw new Error('INVALID_RESPONSE');
    return {
      id: p.id,
      business_id: p.business_id,
      business_name: p.business_name,
      proposer_id: p.proposer_id,
      proposer_name: p.proposer_name,
      target_status: p.target_status as Proposal['target_status'],
      expected_revision: p.expected_revision as number,
      reason: p.reason,
      expires_at: p.expires_at,
      recorded_at: p.recorded_at,
      digest: p.digest,
      state: p.state as ApprovalState,
      can_decide: p.can_decide,
      decision,
    };
  });
  if (new Set(proposals.map((p) => p.id)).size !== proposals.length)
    throw new Error('INVALID_RESPONSE');
  return {
    grant_id: raw.grant_id,
    principal_id: raw.principal_id,
    scope: raw.scope,
    proposals,
    observed_at: raw.observed_at,
    access_expires_at: raw.access_expires_at,
    execution_enabled: false,
    next_cursor: raw.next_cursor as string | undefined,
  };
}
export function approvalsSession(token: string, id?: string) {
  return readSession<ApprovalPage, [cursor: string, business?: string]>(
    async (signal, cursor, business = '') => {
      if (id && !uuid(id)) throw new Error('INVALID_ID');
      const q = new URLSearchParams({ limit: '25' });
      if (cursor) q.set('cursor', cursor);
      if (business) {
        if (!uuid(business)) throw new Error('INVALID_ID');
        q.set('business_id', business);
      }
      const page = parseApprovalPage(
        await approvalFetch(
          token,
          id
            ? `/api/v1/platform/approvals/${id}`
            : `/api/v1/platform/approvals?${q}`,
          signal,
        ),
      );
      if (id && (page.proposals.length !== 1 || page.proposals[0].id !== id))
        throw new Error('INVALID_RESPONSE');
      if (business && page.proposals.some((p) => p.business_id !== business))
        throw new Error('INVALID_RESPONSE');
      if (cursor && page.next_cursor === cursor)
        throw new Error('INVALID_RESPONSE');
      return page;
    },
  );
}
export function parseReceipt(
  raw: unknown,
  intent: Intent,
  identity: { principal_id: string; grant_id: string },
): Receipt {
  const kind = 'decision' in intent.body ? intent.body.decision : 'PROPOSE';
  if (
    !object(raw) ||
    raw.operation_id !== intent.body.operation_id ||
    raw.business_id !== intent.body.business_id ||
    raw.proposal_id !== (intent.proposalId || intent.body.operation_id) ||
    raw.principal_id !== identity.principal_id ||
    raw.grant_id !== identity.grant_id ||
    raw.kind !== kind ||
    !digest(raw.request_digest) ||
    !date(raw.recorded_at) ||
    raw.execution_enabled !== false
  )
    throw new Error('RECEIPT_MISMATCH');
  return {
    operation_id: raw.operation_id as string,
    business_id: raw.business_id as string,
    proposal_id: raw.proposal_id as string,
    principal_id: identity.principal_id,
    grant_id: identity.grant_id,
    kind,
    request_digest: raw.request_digest,
    recorded_at: raw.recorded_at,
    execution_enabled: false,
  };
}
