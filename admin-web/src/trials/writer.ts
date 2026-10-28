import { AccessDenied } from '../tenants/readSession';
import {
  parseTrialReceipt,
  trialFetch,
  TrialError,
  validTrialToken,
  type TrialIntent,
  type TrialReceipt,
} from './api';
export type TrialWrite = {
  kind: 'idle' | 'sending' | 'unknown' | 'accepted' | 'rejected' | 'denied';
  intent?: TrialIntent;
  receipt?: TrialReceipt;
  error?: string;
};
// Owned above the detail panel: closing/refreshing it cannot replace an unknown
// operation. Credentials and the captured serialized intent stay only in memory.
export function trialWriter() {
  let state: TrialWrite = { kind: 'idle' },
    token = '',
    body = '',
    generation = 0,
    controller: AbortController | undefined;
  const listeners = new Set<() => void>();
  const emit = (next: TrialWrite) => {
    state = next;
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
      if (!validTrialToken(replacement)) return;
      token = replacement;
      recover = true;
    }
    if (!validTrialToken(token)) return;
    const intent = state.intent,
      current = ++generation;
    controller = new AbortController();
    const timer = setTimeout(() => controller?.abort(), 12000);
    emit({ kind: 'sending', intent });
    try {
      let raw = await trialFetch(
        token,
        recover
          ? `/api/v1/platform/trial-operations/${intent.operation_id}`
          : `/api/v1/platform/tenants/${intent.business_id}/trial/start`,
        controller.signal,
        recover ? undefined : body,
      );
      if (recover)
        raw =
          raw && typeof raw === 'object' && 'receipt' in raw
            ? raw.receipt
            : undefined;
      const receipt = parseTrialReceipt(raw);
      if (
        receipt.operation_id !== intent.operation_id ||
        receipt.business_id !== intent.business_id ||
        receipt.duration_days !== intent.duration_days ||
        receipt.reason !== intent.reason
      )
        throw new Error('MISMATCHED_RECEIPT');
      if (current === generation) emit({ kind: 'accepted', intent, receipt });
    } catch (e) {
      if (current !== generation) return;
      const code = e instanceof TrialError ? e.code : undefined;
      emit({
        kind:
          e instanceof AccessDenied
            ? 'denied'
            : !recover &&
                ['INVALID_REQUEST', 'TRIAL_ALREADY_STARTED'].includes(
                  code ?? '',
                )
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
    start(credential: string, factory: () => TrialIntent) {
      if (state.kind !== 'idle' || !validTrialToken(credential)) return;
      token = credential;
      const intent = Object.freeze({ ...factory() });
      body = JSON.stringify({
        operation_id: intent.operation_id,
        duration_days: intent.duration_days,
        reason: intent.reason,
      });
      emit({ kind: 'unknown', intent });
      void send();
    },
    retry: () => send(),
    recover: (replacement?: string) => send(true, replacement),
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
