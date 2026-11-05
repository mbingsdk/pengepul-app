import { AuthError, authRequest } from './api';

export type Receipt = {
  operation_id: string;
  business_id?: string;
  account_id?: string;
  invitation_id?: string;
  application_id?: string;
  status: string;
  recorded_at: string;
};

// Only the non-secret operation UUID survives a reload. No session, contact,
// password or form contents are persisted in browser storage.
export class OnboardingCommand {
  readonly id: string;
  private body: unknown;
  private running: Promise<Receipt> | null = null;
  constructor(
    private key: string,
    private storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>,
  ) {
    this.id = storage.getItem(key) || crypto.randomUUID();
    storage.setItem(key, this.id);
  }
  async recover(): Promise<Receipt | null> {
    try {
      return await authRequest<Receipt>(`operations?operation_id=${this.id}`);
    } catch (e) {
      if (e instanceof AuthError && e.code === 'NOT_FOUND') return null;
      throw e;
    }
  }
  send(path: string, body: object, csrf: string): Promise<Receipt> {
    if (this.running) return this.running;
    this.body ??= { ...body, operation_id: this.id };
    this.running = authRequest<Receipt>(path, this.body, csrf).finally(() => {
      this.running = null;
    });
    return this.running;
  }
  complete() {
    this.storage.removeItem(this.key);
  }
}
