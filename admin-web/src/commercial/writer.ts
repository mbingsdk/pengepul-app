import { AccessDenied } from '../tenants/readSession';
import {
  commercialFetch,
  CommercialError,
  validCommercialToken,
  parseCommercialReceipt,
  type CommercialIntent,
  type CommercialReceipt,
} from './api';
export type CommercialWrite = {
  kind: 'idle' | 'sending' | 'unknown' | 'accepted' | 'rejected' | 'denied';
  intent?: CommercialIntent;
  receipt?: CommercialReceipt;
  error?: string;
};
export function commercialWriter() {
  let state: CommercialWrite = { kind: 'idle' },
    token = '',
    body = '',
    generation = 0,
    controller: AbortController | undefined;
  const listeners = new Set<() => void>();
  const emit = (s: CommercialWrite) => {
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
      if (!validCommercialToken(replacement)) return;
      token = replacement;
      recover = true;
    }
    if (!validCommercialToken(token)) return;
    const intent = state.intent,
      current = ++generation;
    controller = new AbortController();
    const timer = setTimeout(() => controller?.abort(), 12000);
    emit({ kind: 'sending', intent });
    try {
      let raw = await commercialFetch(
        token,
        recover
          ? `/api/v1/platform/commercial-operations/${intent.body.operation_id}`
          : intent.path,
        controller.signal,
        recover ? undefined : body,
      );
      if (recover)
        raw =
          raw && typeof raw === 'object' && 'receipt' in raw
            ? raw.receipt
            : undefined;
      const r = parseCommercialReceipt(raw);
      if (
        r.operation_id !== intent.body.operation_id ||
        r.kind !== intent.kind ||
        r.plan_id !== intent.plan_id ||
        r.version !== intent.version ||
        r.snapshot_digest !== intent.snapshot_digest ||
        (intent.business_id && r.business_id !== intent.business_id) ||
        (intent.proposal_id && r.proposal_id !== intent.proposal_id) ||
        (intent.publication_id && r.publication_id !== intent.publication_id)
      )
        throw new Error('MISMATCHED_RECEIPT');
      if (current === generation)
        emit({ kind: 'accepted', intent, receipt: r });
    } catch (e) {
      if (current !== generation) return;
      const code = e instanceof CommercialError ? e.code : undefined;
      emit({
        kind:
          e instanceof AccessDenied
            ? 'denied'
            : !recover &&
                [
                  'INVALID_REQUEST',
                  'COMMERCIAL_VALIDATION_REQUIRED',
                  'COMMERCIAL_STATE_CONFLICT',
                  'COMMERCIAL_NOT_FOUND',
                  'INDEPENDENT_OPERATOR_REQUIRED',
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
    start(credential: string, factory: () => CommercialIntent) {
      if (state.kind !== 'idle' || !validCommercialToken(credential)) return;
      const intent = JSON.parse(JSON.stringify(factory())) as CommercialIntent;
      token = credential;
      body = JSON.stringify(intent.body);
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
