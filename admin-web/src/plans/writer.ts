import { AccessDenied } from '../tenants/readSession';
import { uuid } from '../approvals/api';
import {
  parseVersion,
  planFetch,
  PlanError,
  validPlanToken,
  type Intent,
  type Receipt,
} from './api';
export type Write = {
  kind: 'idle' | 'sending' | 'unknown' | 'accepted' | 'rejected' | 'denied';
  intent?: Intent;
  receipt?: Receipt;
  error?: string;
};
export function planWriter() {
  let state: Write = { kind: 'idle' },
    token = '',
    body = '',
    generation = 0,
    controller: AbortController | undefined;
  const listeners = new Set<() => void>();
  const emit = (s: Write) => {
    state = s;
    listeners.forEach((f) => f());
  };
  async function send(recover = false, replacement?: string) {
    if (
      !state.intent ||
      state.kind === 'sending' ||
      state.kind === 'accepted' ||
      state.kind === 'rejected'
    )
      return;
    if (replacement) {
      if (!validPlanToken(replacement)) return;
      token = replacement;
      recover = true;
    }
    if (!validPlanToken(token)) return;
    const intent = state.intent,
      current = ++generation;
    controller = new AbortController();
    const timer = setTimeout(() => controller?.abort(), 12000);
    emit({ kind: 'sending', intent });
    try {
      let raw = await planFetch(
        token,
        recover
          ? `/api/v1/platform/plan-operations/${intent.operation_id}`
          : `/api/v1/platform/plans/${intent.plan_id}/drafts`,
        controller.signal,
        recover ? undefined : body,
      );
      if (recover)
        raw =
          raw && typeof raw === 'object' && 'receipt' in raw
            ? raw.receipt
            : undefined;
      const v = parseVersion(raw);
      const r = raw as Receipt;
      const canonical = (d: Intent['draft']) =>
        JSON.stringify({
          ...d,
          entitlements: {
            ...d.entitlements,
            features: [...d.entitlements.features].sort((a, b) =>
              a.code.localeCompare(b.code),
            ),
            usage: [...d.entitlements.usage].sort((a, b) =>
              a.code.localeCompare(b.code),
            ),
          },
        });
      if (
        v.plan_id !== intent.plan_id ||
        v.operation_id !== intent.operation_id ||
        v.version !== (BigInt(intent.expected_version) + 1n).toString() ||
        canonical(v.draft) !== canonical(intent.draft) ||
        v.reason !== intent.reason ||
        r.publication_enabled !== false ||
        !uuid(r.grant_id) ||
        typeof r.request_digest !== 'string' ||
        !/^[0-9a-f]{64}$/.test(r.request_digest)
      )
        throw new Error('MISMATCHED_RECEIPT');
      if (current === generation)
        emit({
          kind: 'accepted',
          intent,
          receipt: {
            ...v,
            grant_id: r.grant_id,
            request_digest: r.request_digest,
            publication_enabled: false,
          },
        });
    } catch (e) {
      if (current !== generation) return;
      const code = e instanceof PlanError ? e.code : undefined;
      emit({
        kind:
          e instanceof AccessDenied
            ? 'denied'
            : !recover &&
                [
                  'INVALID_REQUEST',
                  'PLAN_VERSION_STALE',
                  'PLAN_NOT_FOUND',
                ].includes(code ?? '')
              ? 'rejected'
              : 'unknown',
        intent,
        error: code ?? 'Hasil belum diketahui',
      });
    } finally {
      clearTimeout(timer);
    }
  }
  return {
    subscribe(f: () => void) {
      listeners.add(f);
      return () => {
        listeners.delete(f);
      };
    },
    snapshot: () => state,
    start(credential: string, factory: () => Intent) {
      if (state.kind !== 'idle' || !validPlanToken(credential)) return;
      token = credential;
      const intent = JSON.parse(JSON.stringify(factory())) as Intent;
      body = JSON.stringify({
        operation_id: intent.operation_id,
        expected_version: intent.expected_version,
        reason: intent.reason,
        draft: intent.draft,
      });
      emit({ kind: 'unknown', intent });
      void send();
    },
    retry: () => send(),
    recover: (token?: string) => send(true, token),
    reset() {
      if (state.kind !== 'accepted' && state.kind !== 'rejected') return;
      token = '';
      body = '';
      emit({ kind: 'idle' });
    },
    dispose() {
      generation++;
      controller?.abort();
      token = '';
      body = '';
      state = { kind: 'idle' };
      listeners.clear();
    },
  };
}
