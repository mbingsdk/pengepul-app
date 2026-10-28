import { readSession } from '../tenants/readSession';
import { approvalFetch, uuid } from './api';

export const preflightLabels = {
  APPROVED_DECISION: 'Keputusan disetujui',
  CURRENT_REVISION: 'Revisi usaha sesuai',
  LIFECYCLE_BASELINE: 'Status usaha dikenali',
  INDEPENDENT_IDENTITIES: 'Dua identitas independen',
  PROPOSER_AUTHORITY: 'Grant pengusul berlaku',
  APPROVER_AUTHORITY: 'Grant approver berlaku',
  PROPOSAL_DEADLINE: 'Proposal belum kedaluwarsa',
  EVIDENCE_INTEGRITY: 'Bukti persetujuan utuh',
  CONFLICTING_PROPOSALS: 'Tidak ada proposal bersaing',
  ENFORCEMENT_POLICY: 'Kebijakan akses disetujui',
  OFFLINE_RECOVERY_READINESS: 'Pemulihan antrean offline terverifikasi',
  ROLLOUT_ROLLBACK_READINESS: 'Rollout dan rollback terverifikasi',
  CLOSURE_OBLIGATIONS: 'Kewajiban sebelum penutupan terverifikasi',
  EXECUTION_GATE: 'Penerapan status diizinkan',
} as const;
export type PreflightCode = keyof typeof preflightLabels;
export type PreflightReport = {
  proposal_id: string;
  business_id: string;
  principal_id: string;
  grant_id: string;
  status: 'BLOCKED';
  execution_enabled: false;
  observed_at: string;
  access_expires_at: string;
  checks: { code: PreflightCode; status: 'PASS' | 'BLOCKED' | 'UNKNOWN' }[];
};
export type PreflightIdentity = Pick<
  PreflightReport,
  'proposal_id' | 'business_id' | 'principal_id' | 'grant_id'
> & { target_status: string };

export function parsePreflight(
  raw: unknown,
  identity: PreflightIdentity,
): PreflightReport {
  if (!raw || typeof raw !== 'object') throw new Error('INVALID_PREFLIGHT');
  const r = raw as Record<string, unknown>;
  for (const key of [
    'proposal_id',
    'business_id',
    'principal_id',
    'grant_id',
  ] as const) {
    if (!uuid(r[key]) || r[key] !== identity[key])
      throw new Error('INVALID_PREFLIGHT');
  }
  if (
    r.status !== 'BLOCKED' ||
    r.execution_enabled !== false ||
    typeof r.observed_at !== 'string' ||
    !Number.isFinite(Date.parse(r.observed_at)) ||
    typeof r.access_expires_at !== 'string' ||
    !Number.isFinite(Date.parse(r.access_expires_at)) ||
    Date.parse(r.access_expires_at) <= Date.parse(r.observed_at) ||
    !Array.isArray(r.checks)
  )
    throw new Error('INVALID_PREFLIGHT');
  const required = Object.keys(preflightLabels).filter(
    (k) => k !== 'CLOSURE_OBLIGATIONS' || identity.target_status === 'CLOSED',
  );
  if (r.checks.length !== required.length) throw new Error('INVALID_PREFLIGHT');
  const seen = new Set<string>();
  const checks = r.checks.map((c: unknown) => {
    if (!c || typeof c !== 'object') throw new Error('INVALID_PREFLIGHT');
    const value = c as Record<string, unknown>;
    if (
      typeof value.code !== 'string' ||
      !required.includes(value.code) ||
      seen.has(value.code) ||
      !['PASS', 'BLOCKED', 'UNKNOWN'].includes(String(value.status))
    )
      throw new Error('INVALID_PREFLIGHT');
    seen.add(value.code);
    // M5 has no verified enforcement, cross-module obligations or executor.
    if (
      [
        'ENFORCEMENT_POLICY',
        'OFFLINE_RECOVERY_READINESS',
        'ROLLOUT_ROLLBACK_READINESS',
        'CLOSURE_OBLIGATIONS',
      ].includes(value.code) &&
      value.status !== 'UNKNOWN'
    )
      throw new Error('INVALID_PREFLIGHT');
    if (value.code === 'EXECUTION_GATE' && value.status !== 'BLOCKED')
      throw new Error('INVALID_PREFLIGHT');
    return {
      code: value.code as PreflightCode,
      status: value.status as PreflightReport['checks'][number]['status'],
    };
  });
  return {
    proposal_id: identity.proposal_id,
    business_id: identity.business_id,
    principal_id: identity.principal_id,
    grant_id: identity.grant_id,
    status: 'BLOCKED',
    execution_enabled: false,
    observed_at: r.observed_at,
    access_expires_at: r.access_expires_at,
    checks,
  };
}
export function preflightSession(token: string, identity: PreflightIdentity) {
  return readSession<PreflightReport, []>(async (signal) =>
    parsePreflight(
      await approvalFetch(
        token,
        `/api/v1/platform/approvals/${identity.proposal_id}/preflight`,
        signal,
      ),
      identity,
    ),
  );
}
