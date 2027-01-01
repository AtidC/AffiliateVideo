import { api } from '../../core/api/client';

export interface WalletSummary {
  availableSatang: number;
  reservedSatang: number;
}

export function parseWalletSummary(json: Record<string, unknown>): WalletSummary {
  return {
    availableSatang: Number(json.available ?? 0),
    reservedSatang: Number(json.reserved ?? 0),
  };
}

// In-flight deduplication: concurrent callers (including React StrictMode's
// double-mount in dev) share one HTTP request instead of firing duplicates.
let inFlightWallet: Promise<WalletSummary> | null = null;
let inFlightTransactions: Promise<Record<string, unknown>[]> | null = null;

export function getWallet(): Promise<WalletSummary> {
  if (inFlightWallet !== null) return inFlightWallet;
  const request = api
    .get<Record<string, unknown>>('/v1/wallet')
    .then(parseWalletSummary)
    .finally(() => {
      inFlightWallet = null;
    });
  inFlightWallet = request;
  return request;
}

export function getTransactions(): Promise<Record<string, unknown>[]> {
  if (inFlightTransactions !== null) return inFlightTransactions;
  const request = api
    .get<Record<string, unknown>>('/v1/wallet/transactions')
    .then((data) => {
      const items = (data.transactions as unknown[] | undefined) ?? [];
      return items.filter(
        (t): t is Record<string, unknown> => typeof t === 'object' && t !== null,
      );
    })
    .finally(() => {
      inFlightTransactions = null;
    });
  inFlightTransactions = request;
  return request;
}

export async function topup(input: {
  amountSatang: number;
  idempotencyKey: string;
}): Promise<WalletSummary> {
  const data = await api.post<Record<string, unknown>>('/v1/wallet/topups', {
    amountSatang: input.amountSatang,
    idempotencyKey: input.idempotencyKey,
  });
  return parseWalletSummary(data);
}

export interface PaymentIntent {
  id: string;
  userId: string;
  amount: number;
  status: 'pending' | 'succeeded' | 'failed' | 'expired' | string;
  provider: string;
  gatewayRef: string;
  qrImageUrl?: string;
  expiresAt?: string;
}

export function createPromptPayTopup(input: {
  amountSatang: number;
  idempotencyKey: string;
}): Promise<PaymentIntent> {
  return api.post<PaymentIntent>('/v1/payments/promptpay', {
    amountSatang: input.amountSatang,
    idempotencyKey: input.idempotencyKey,
  });
}

export function getPaymentIntent(id: string): Promise<PaymentIntent> {
  return api.get<PaymentIntent>(`/v1/payments/${encodeURIComponent(id)}`);
}

export function simulateMockPayment(
  id: string,
  status: 'successful' | 'failed' | 'expired' = 'successful',
): Promise<PaymentIntent> {
  return api.post<PaymentIntent>(`/v1/payments/${encodeURIComponent(id)}/simulate`, {
    status,
  });
}
