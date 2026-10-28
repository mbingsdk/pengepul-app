import { AccessDenied, readSession } from '../tenants/readSession';
import { uuid } from '../approvals/api';
import { decimal, parseVersion, type Version } from '../plans/api';
export const policy = 'M8_V1';
export const validCommercialToken = (v: string) =>
  /^lame_commercial_[0-9a-f]{64}$/.test(v);
const object = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === 'object';
const date = (v: unknown): v is string =>
  typeof v === 'string' && Number.isFinite(Date.parse(v));
const digest = (v: unknown): v is string =>
  typeof v === 'string' && /^[0-9a-f]{64}$/.test(v);
export class CommercialError extends Error {
  constructor(public code: string) {
    super(code);
  }
}
export async function commercialFetch(
  token: string,
  path: string,
  signal: AbortSignal,
  body?: string,
): Promise<unknown> {
  if (!/^lame_(commercial|plan|platform)_[0-9a-f]{64}$/.test(token))
    throw new AccessDenied();
  const r = await fetch(path, {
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
  const raw: unknown = await r.json().catch(() => undefined);
  if (
    r.status === 401 ||
    (r.status === 403 &&
      (!object(raw) || raw.code !== 'INDEPENDENT_OPERATOR_REQUIRED'))
  )
    throw new AccessDenied();
  if (!r.ok) {
    const codes = [
      'INVALID_REQUEST',
      'COMMERCIAL_NOT_FOUND',
      'INDEPENDENT_OPERATOR_REQUIRED',
      'COMMERCIAL_VALIDATION_REQUIRED',
      'COMMERCIAL_OPERATION_CONFLICT',
      'COMMERCIAL_STATE_CONFLICT',
      'COMMERCIAL_CONFLICT',
    ];
    throw new CommercialError(
      object(raw) && typeof raw.code === 'string' && codes.includes(raw.code)
        ? raw.code
        : 'COMMERCIAL_UNAVAILABLE',
    );
  }
  return raw;
}
export type CommercialReceipt = {
  operation_id: string;
  kind: 'PROPOSE' | 'PUBLISH' | 'ASSIGN';
  plan_id: string;
  version: string;
  snapshot_digest: string;
  principal_id: string;
  grant_id: string;
  request_digest: string;
  recorded_at: string;
  business_id?: string;
  proposal_id?: string;
  publication_id?: string;
  started_at?: string;
  ends_at?: string;
  enforcement_enabled: false;
};
export type CommercialIntent = {
  kind: CommercialReceipt['kind'];
  path: string;
  body: Record<string, unknown> & { operation_id: string };
  plan_id: string;
  version: string;
  snapshot_digest: string;
  business_id?: string;
  proposal_id?: string;
  publication_id?: string;
};
export function parseCommercialReceipt(v: unknown): CommercialReceipt {
  if (
    !object(v) ||
    !uuid(v.operation_id) ||
    !['PROPOSE', 'PUBLISH', 'ASSIGN'].includes(String(v.kind)) ||
    !uuid(v.plan_id) ||
    !decimal(v.version) ||
    v.version === '0' ||
    !digest(v.snapshot_digest) ||
    !uuid(v.principal_id) ||
    !uuid(v.grant_id) ||
    !digest(v.request_digest) ||
    !date(v.recorded_at) ||
    v.enforcement_enabled !== false
  )
    throw new Error('INVALID_RECEIPT');
  if (
    v.kind === 'ASSIGN' &&
    (!uuid(v.business_id) ||
      !uuid(v.publication_id) ||
      !date(v.started_at) ||
      !date(v.ends_at) ||
      Date.parse(v.ends_at) <= Date.parse(v.started_at))
  )
    throw new Error('INVALID_ASSIGNMENT');
  if (v.kind === 'PROPOSE' && v.proposal_id !== v.operation_id)
    throw new Error('INVALID_PROPOSAL');
  if (
    v.kind === 'PUBLISH' &&
    (!uuid(v.proposal_id) || v.publication_id !== v.operation_id)
  )
    throw new Error('INVALID_PUBLICATION');
  return {
    operation_id: v.operation_id,
    kind: v.kind as CommercialReceipt['kind'],
    plan_id: v.plan_id,
    version: v.version,
    snapshot_digest: v.snapshot_digest,
    principal_id: v.principal_id,
    grant_id: v.grant_id,
    request_digest: v.request_digest,
    recorded_at: v.recorded_at,
    enforcement_enabled: false,
    ...(v.business_id ? { business_id: v.business_id as string } : {}),
    ...(v.proposal_id ? { proposal_id: v.proposal_id as string } : {}),
    ...(v.publication_id ? { publication_id: v.publication_id as string } : {}),
    ...(v.started_at
      ? { started_at: v.started_at as string, ends_at: v.ends_at as string }
      : {}),
  };
}
export type Proposal = {
  id: string;
  plan_id: string;
  version: string;
  snapshot_digest: string;
  proposer_id: string;
  recorded_at: string;
  expires_at: string;
  zero_price_confirmed: boolean;
  reason: string;
  state: 'PENDING' | 'EXPIRED' | 'REVOKED' | 'PUBLISHED' | 'SUPERSEDED';
  publication?: { operation_id: string; recorded_at: string };
};
export type PublicationPage = {
  proposals: Proposal[];
  offers: Version[];
  next_cursor?: string;
  observed_at: string;
  access_expires_at: string;
  enforcement_enabled: false;
};
function times(v: Record<string, unknown>) {
  if (
    !date(v.observed_at) ||
    !date(v.access_expires_at) ||
    Date.parse(v.access_expires_at) <= Date.parse(v.observed_at) ||
    v.enforcement_enabled !== false
  )
    throw new Error('INVALID_OBSERVATION');
  return {
    observed_at: v.observed_at,
    access_expires_at: v.access_expires_at,
    enforcement_enabled: false as const,
  };
}
export function parsePublications(
  v: unknown,
  source?: Version,
): PublicationPage {
  if (
    !object(v) ||
    !Array.isArray(v.proposals) ||
    !Array.isArray(v.offers) ||
    v.proposals.length > 25 ||
    v.offers.length > 25 ||
    (v.next_cursor !== undefined &&
      (typeof v.next_cursor !== 'string' || v.next_cursor.length > 512))
  )
    throw new Error('INVALID_PAGE');
  const observation = times(v);
  const proposals = v.proposals.map((p: unknown): Proposal => {
    if (
      !object(p) ||
      !uuid(p.id) ||
      !uuid(p.plan_id) ||
      !decimal(p.version) ||
      p.version === '0' ||
      !digest(p.snapshot_digest) ||
      !uuid(p.proposer_id) ||
      !date(p.recorded_at) ||
      !date(p.expires_at) ||
      typeof p.zero_price_confirmed !== 'boolean' ||
      typeof p.reason !== 'string' ||
      !['PENDING', 'EXPIRED', 'REVOKED', 'PUBLISHED', 'SUPERSEDED'].includes(
        String(p.state),
      ) ||
      (source &&
        (p.plan_id !== source.plan_id ||
          p.version !== source.version ||
          p.snapshot_digest !== source.snapshot_digest))
    )
      throw new Error('INVALID_PROPOSAL');
    let publication: Proposal['publication'];
    if (p.publication !== undefined) {
      if (
        !object(p.publication) ||
        !uuid(p.publication.operation_id) ||
        !date(p.publication.recorded_at)
      )
        throw new Error('INVALID_PUBLICATION');
      publication = {
        operation_id: p.publication.operation_id,
        recorded_at: p.publication.recorded_at,
      };
    }
    if ((p.state === 'PUBLISHED' || p.state === 'SUPERSEDED') && !publication)
      throw new Error('INVALID_PUBLICATION');
    return {
      id: p.id,
      plan_id: p.plan_id,
      version: p.version,
      snapshot_digest: p.snapshot_digest,
      proposer_id: p.proposer_id,
      recorded_at: p.recorded_at,
      expires_at: p.expires_at,
      zero_price_confirmed: p.zero_price_confirmed,
      reason: p.reason,
      state: p.state as Proposal['state'],
      ...(publication ? { publication } : {}),
    };
  });
  const offers = v.offers.map(parseVersion);
  if (
    offers.some((o) => o.status !== 'PUBLISHED' || !o.publication) ||
    new Set(offers.map((o) => o.publication!.operation_id)).size !==
      offers.length ||
    new Set(proposals.map((p) => p.id)).size !== proposals.length
  )
    throw new Error('INVALID_OFFERS');
  return {
    ...observation,
    proposals,
    offers,
    next_cursor: v.next_cursor as string | undefined,
  };
}
export function publicationSession(token: string, source?: Version) {
  return readSession<PublicationPage, [cursor?: string]>(
    async (signal, cursor = '') => {
      if (!/^lame_plan_[0-9a-f]{64}$/.test(token)) throw new AccessDenied();
      const q = new URLSearchParams({ limit: '25' });
      if (cursor) q.set('cursor', cursor);
      const page = parsePublications(
        await commercialFetch(
          token,
          source
            ? `/api/v1/platform/plans/${source.plan_id}/versions/${source.version}/publication-proposals?${q}`
            : `/api/v1/platform/published-plans?${q}`,
          signal,
        ),
        source,
      );
      if (cursor && page.next_cursor === cursor)
        throw new Error('INVALID_CURSOR');
      return page;
    },
  );
}
export type SubscriptionPage = {
  business_id: string;
  status: 'NOT_ASSIGNED' | 'ACTIVE' | 'EXPIRED' | 'UNKNOWN';
  history: CommercialReceipt[];
  offer?: Version;
  observed_at: string;
  access_expires_at: string;
  enforcement_enabled: false;
};
export function parseSubscription(
  v: unknown,
  business: string,
): SubscriptionPage {
  if (
    !object(v) ||
    v.business_id !== business ||
    !uuid(business) ||
    !['NOT_ASSIGNED', 'ACTIVE', 'EXPIRED', 'UNKNOWN'].includes(
      String(v.status),
    ) ||
    !Array.isArray(v.history) ||
    v.history.length > 1
  )
    throw new Error('INVALID_SUBSCRIPTION');
  const observation = times(v);
  const history = v.history.map(parseCommercialReceipt);
  let offer: Version | undefined;
  if (v.offer !== undefined) offer = parseVersion(v.offer);
  if (history.length === 0) {
    if (v.status !== 'NOT_ASSIGNED' || offer) throw new Error('INVALID_EMPTY');
  } else {
    const r = history[0];
    if (
      r.kind !== 'ASSIGN' ||
      r.business_id !== business ||
      !offer ||
      offer.status !== 'PUBLISHED' ||
      offer.plan_id !== r.plan_id ||
      offer.version !== r.version ||
      offer.snapshot_digest !== r.snapshot_digest ||
      offer.publication?.operation_id !== r.publication_id
    )
      throw new Error('INVALID_PIN');
    const now = Date.parse(observation.observed_at);
    const expected =
      now < Date.parse(r.started_at!)
        ? 'UNKNOWN'
        : now >= Date.parse(r.ends_at!)
          ? 'EXPIRED'
          : 'ACTIVE';
    if (v.status !== expected) throw new Error('INVALID_STATUS');
  }
  return {
    business_id: business,
    status: v.status as SubscriptionPage['status'],
    history,
    offer,
    ...observation,
  };
}
export function subscriptionSession(token: string, business: string) {
  return readSession<SubscriptionPage, []>(async (signal) => {
    if (!/^lame_platform_[0-9a-f]{64}$/.test(token) || !uuid(business))
      throw new AccessDenied();
    return parseSubscription(
      await commercialFetch(
        token,
        `/api/v1/platform/tenants/${business}/subscription`,
        signal,
      ),
      business,
    );
  });
}
export function commercialEligible(v: Version) {
  const d = v.draft;
  return (
    d.price_rupiah !== null &&
    d.period !== null &&
    ((d.period.unit === 'DAYS' && d.period.count <= 3660) ||
      (d.period.unit === 'MONTHS' && d.period.count <= 120)) &&
    d.entitlements.features.length > 0 &&
    d.entitlements.users.mode !== 'UNSPECIFIED' &&
    d.entitlements.devices.mode !== 'UNSPECIFIED' &&
    d.entitlements.usage.every((u) => u.limit.mode !== 'UNSPECIFIED')
  );
}
