import { api } from '../../core/api/client';

export interface WalletSummary {
  availableSatang: number;
  reservedSatang: number;
}

export function walletSummaryFromJson(json: Record<string, unknown>): WalletSummary {
  return {
    availableSatang: Number(json.available ?? 0),
    reservedSatang: Number(json.reserved ?? 0),
  };
}

export async function getWallet(): Promise<WalletSummary> {
  return walletSummaryFromJson(await api.get<Record<string, unknown>>('/v1/wallet'));
}

export async function getTransactions(): Promise<Record<string, unknown>[]> {
  const data = await api.get<Record<string, unknown>>('/v1/wallet/transactions');
  const items = (data.transactions as unknown[] | undefined) ?? [];
  return items.filter(
    (t): t is Record<string, unknown> => typeof t === 'object' && t !== null,
  );
}

export async function topup(input: {
  amountSatang: number;
  idempotencyKey: string;
}): Promise<WalletSummary> {
  const data = await api.post<Record<string, unknown>>('/v1/wallet/topups', {
    amountSatang: input.amountSatang,
    idempotencyKey: input.idempotencyKey,
  });
  return walletSummaryFromJson(data);
}
