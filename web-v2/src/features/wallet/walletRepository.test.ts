import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  createPromptPayTopup,
  getPaymentIntent,
  simulateMockPayment,
} from './walletRepository';

describe('walletRepository PromptPay endpoints', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('posts to /v1/payments/promptpay and returns PaymentIntent', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      text: async () =>
        JSON.stringify({
          id: 'pay-123',
          userId: 'u1',
          amount: 20000,
          status: 'pending',
          provider: 'omise',
          gatewayRef: 'chrg_test_1',
          qrImageUrl: 'https://api.omise.co/charges/chrg_test_1/documents/qr',
          expiresAt: '2026-12-27T12:00:00Z',
        }),
    });
    vi.stubGlobal('fetch', fetchMock);

    const intent = await createPromptPayTopup({
      amountSatang: 20000,
      idempotencyKey: 'idem-1',
    });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toContain('/v1/payments/promptpay');
    expect(init.method).toBe('POST');
    expect(JSON.parse(String(init.body))).toEqual({
      amountSatang: 20000,
      idempotencyKey: 'idem-1',
    });
    expect(intent.status).toBe('pending');
    expect(intent.amount).toBe(20000);
    expect(intent.qrImageUrl).toContain('documents/qr');
  });

  it('gets /v1/payments/:id', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      text: async () =>
        JSON.stringify({
          id: 'pay-123',
          userId: 'u1',
          amount: 20000,
          status: 'succeeded',
          provider: 'omise',
          gatewayRef: 'chrg_test_1',
        }),
    });
    vi.stubGlobal('fetch', fetchMock);

    const intent = await getPaymentIntent('pay-123');
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toContain('/v1/payments/pay-123');
    expect(init.method).toBe('GET');
    expect(intent.status).toBe('succeeded');
  });

  it('posts to /v1/payments/:id/simulate', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      text: async () =>
        JSON.stringify({
          id: 'pay-mock-1',
          userId: 'u1',
          amount: 10000,
          status: 'succeeded',
          provider: 'omise_mock',
          gatewayRef: 'chrg_mock_1',
        }),
    });
    vi.stubGlobal('fetch', fetchMock);

    const intent = await simulateMockPayment('pay-mock-1', 'successful');
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toContain('/v1/payments/pay-mock-1/simulate');
    expect(init.method).toBe('POST');
    expect(JSON.parse(String(init.body))).toEqual({ status: 'successful' });
    expect(intent.status).toBe('succeeded');
  });
});
