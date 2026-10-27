export class AccessDenied extends Error {}
export type ReadState<P> = {
  kind: 'idle' | 'loading' | 'ready' | 'error' | 'denied';
  page?: P;
};

// Memory-only state: late responses cannot restore a cleared session. No bearer
// or directory data is persisted or stored in TanStack query keys.
export function readSession<
  P extends { observed_at: string; access_expires_at: string },
  A extends unknown[],
>(loader: (signal: AbortSignal, ...args: A) => Promise<P>) {
  let state: ReadState<P> = { kind: 'idle' };
  let generation = 0;
  let controller: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const listeners = new Set<() => void>();
  const emit = (next: ReadState<P>) => {
    state = next;
    listeners.forEach((fn) => fn());
  };
  const clear = () => {
    generation++;
    controller?.abort();
    clearTimeout(timer);
    emit({ kind: 'idle' });
  };
  return {
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => {
        listeners.delete(fn);
      };
    },
    snapshot: () => state,
    clear,
    async load(...args: A) {
      clear();
      const current = generation;
      controller = new AbortController();
      emit({ kind: 'loading' });
      const started = performance.now();
      try {
        const page = await loader(controller.signal, ...args);
        if (current !== generation) return;
        const ttl =
          Math.min(
            Date.parse(page.access_expires_at) - Date.parse(page.observed_at),
            8 * 60 * 60 * 1000,
          ) -
          (performance.now() - started);
        // Subtract the whole request duration conservatively, without trusting
        // the workstation's wall clock or briefly exposing an expired response.
        if (ttl <= 0) {
          emit({ kind: 'denied' });
          return;
        }
        emit({ kind: 'ready', page });
        timer = setTimeout(
          () => {
            generation++;
            controller?.abort();
            emit({ kind: 'denied' });
          },
          Math.max(0, ttl),
        );
      } catch (error) {
        if (current !== generation) return;
        emit({ kind: error instanceof AccessDenied ? 'denied' : 'error' });
      }
    },
  };
}
