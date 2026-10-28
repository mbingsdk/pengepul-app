import { AccessDenied } from '../tenants/readSession';
import {
  billingFetch,
  BillingError,
  validBillingToken,
  parseReceipt,
  type BillingIntent,
  type BillingReceipt,
} from './api';
export type BillingWrite = {
  kind: 'idle' | 'sending' | 'unknown' | 'accepted' | 'rejected' | 'denied';
  intent?: BillingIntent;
  receipt?: BillingReceipt;
  error?: string;
};
export function billingWriter() {
  let state: BillingWrite = { kind: 'idle' },
    token = '',
    body = '',
    generation = 0,
    controller: AbortController | undefined;
  const listeners = new Set<() => void>();
  const emit = (s: BillingWrite) => {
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
      if (!validBillingToken(replacement)) return;
      token = replacement;
      recover = true;
    }
    if (!validBillingToken(token)) return;
    const intent = state.intent,
      current = ++generation;
    controller = new AbortController();
    const timer = setTimeout(() => controller?.abort(), 12000);
    emit({ kind: 'sending', intent });
    try {
      let raw = await billingFetch(
        token,
        recover
          ? `/api/v1/platform/invoice-operations/${intent.body.operation_id}`
          : intent.path,
        controller.signal,
        recover ? undefined : body,
      );
      if (recover)
        raw =
          raw && typeof raw === 'object' && 'receipt' in raw
            ? raw.receipt
            : undefined;
      const r = parseReceipt(raw);
      if (
        r.operation_id !== intent.body.operation_id ||
        r.kind !== intent.kind ||
        r.business_id !== intent.business_id ||
        r.invoice_id !== intent.invoice_id ||
        r.subscription_id !== intent.subscription_id ||
        r.amount_rupiah !== intent.amount_rupiah ||
        (intent.kind === 'PAYMENT' &&
          (r.method !== intent.body.method ||
            r.evidence_reference !== intent.body.evidence_reference))
      )
        throw new Error('MISMATCHED_RECEIPT');
      if (current === generation)
        emit({ kind: 'accepted', intent, receipt: r });
    } catch (e) {
      if (current !== generation) return;
      const code = e instanceof BillingError ? e.code : undefined;
      emit({
        kind:
          e instanceof AccessDenied
            ? 'denied'
            : !recover &&
                [
                  'INVALID_REQUEST',
                  'BILLING_CONFLICT',
                  'BILLING_STATE_CONFLICT',
                  'BILLING_NOT_FOUND',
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
    start(credential: string, factory: () => BillingIntent) {
      if (state.kind !== 'idle' || !validBillingToken(credential)) return;
      const intent = JSON.parse(JSON.stringify(factory())) as BillingIntent;
      token = credential;
      body = JSON.stringify(intent.body);
      emit({ kind: 'unknown', intent });
      void send();
    },
    retry: () => send(),
    recover: (token?: string) => send(true, token),
    clearCredential() {
      generation++;
      controller?.abort();
      token = '';
      if (
        state.intent &&
        state.kind !== 'accepted' &&
        state.kind !== 'rejected'
      )
        emit({ kind: 'denied', intent: state.intent });
    },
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
