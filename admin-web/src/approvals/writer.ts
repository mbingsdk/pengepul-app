import { AccessDenied } from '../tenants/readSession';
import {
  approvalFetch,
  ApprovalError,
  parseReceipt,
  type Intent,
  type Receipt,
} from './api';
export type WriteState = {
  kind: 'idle' | 'sending' | 'unknown' | 'accepted' | 'rejected' | 'denied';
  intent?: Intent;
  receipt?: Receipt;
  error?: string;
};

// One immutable in-memory intent per session. Double clicks, retry and recovery
// retain the same operation ID and serialized payload; no optimistic acceptance.
export function approvalWriter(
  token: string,
  initialIdentity?: { principal_id: string; grant_id: string },
) {
  let identity = initialIdentity;
  let state: WriteState = { kind: 'idle' };
  let serialized = '';
  let generation = 0;
  let controller: AbortController | undefined;
  const listeners = new Set<() => void>();
  const emit = (next: WriteState) => {
    state = next;
    listeners.forEach((f) => f());
  };
  async function send(recover = false) {
    if (
      !identity ||
      !state.intent ||
      state.kind === 'sending' ||
      state.kind === 'accepted' ||
      state.kind === 'denied'
    )
      return;
    const intent = state.intent;
    const current = ++generation;
    controller = new AbortController();
    emit({ kind: 'sending', intent });
    try {
      let raw = await approvalFetch(
        token,
        recover
          ? `/api/v1/platform/approval-operations/${intent.body.operation_id}`
          : intent.proposalId
            ? `/api/v1/platform/approvals/${intent.proposalId}/decisions`
            : '/api/v1/platform/approvals',
        controller.signal,
        recover ? undefined : serialized,
      );
      if (recover)
        raw =
          raw && typeof raw === 'object' && 'receipt' in raw
            ? raw.receipt
            : undefined;
      const receipt = parseReceipt(raw, intent, identity);
      if (current !== generation) return;
      emit({ kind: 'accepted', intent, receipt });
    } catch (error) {
      if (current !== generation) return;
      const code = error instanceof ApprovalError ? error.code : undefined;
      const rejected =
        !recover &&
        code !== undefined &&
        [
          'INVALID_REQUEST',
          'INDEPENDENT_APPROVER_REQUIRED',
          'STALE_LIFECYCLE_REVISION',
          'APPROVAL_NOT_PENDING',
          'APPROVAL_CONFLICT',
        ].includes(code);
      emit({
        kind:
          error instanceof AccessDenied
            ? 'denied'
            : rejected
              ? 'rejected'
              : 'unknown',
        intent,
        error: code ?? 'Hasil belum dapat dipastikan',
      });
    }
  }
  return {
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => {
        listeners.delete(fn);
      };
    },
    snapshot: () => state,
    start(factory: () => Intent, actor = initialIdentity) {
      if (state.kind !== 'idle' || !actor) return;
      identity = { ...actor };
      const intent = JSON.parse(JSON.stringify(factory())) as Intent;
      serialized = JSON.stringify(intent.body);
      emit({ kind: 'unknown', intent });
      void send();
    },
    retry: () => send(),
    recover: () => send(true),
    reset() {
      if (state.kind !== 'accepted' && state.kind !== 'rejected') return;
      serialized = '';
      emit({ kind: 'idle' });
    },
    dispose() {
      generation++;
      controller?.abort();
      serialized = '';
      state = { kind: 'idle' };
      listeners.clear();
    },
  };
}
