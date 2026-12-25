import { describe, expect, it } from 'vitest';
import { formatWalletPill } from './WalletContext';

describe('formatWalletPill', () => {
  it('shows loading text while loading without a wallet', () => {
    expect(formatWalletPill(null, true, null)).toBe('กำลังโหลด...');
  });

  it('shows connection error text on error without a wallet', () => {
    expect(formatWalletPill(null, false, 'network down')).toBe('เชื่อมต่อไม่ได้');
  });

  it('formats real satang values from the backend', () => {
    expect(formatWalletPill({ availableSatang: 0, reservedSatang: 0 }, false, null)).toBe('฿0.00');
    expect(
      formatWalletPill({ availableSatang: 10000, reservedSatang: 0 }, false, null),
    ).toBe('฿100.00');
    expect(
      formatWalletPill({ availableSatang: 32550, reservedSatang: 500 }, false, null),
    ).toBe('฿325.50');
  });

  it('prefers the wallet value over loading/error state once loaded', () => {
    expect(
      formatWalletPill({ availableSatang: 10000, reservedSatang: 0 }, true, 'ignored'),
    ).toBe('฿100.00');
  });

  it('shows an em dash when idle with no wallet and no error', () => {
    expect(formatWalletPill(null, false, null)).toBe('—');
  });
});

// --- In-flight deduplication tests (TASK-011) ---

import { afterEach, vi } from 'vitest';
import { getTransactions, getWallet } from './walletRepository';

const originalFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = originalFetch;
  vi.restoreAllMocks();
});

function mockFetchSequence(responses: Array<{ status: number; body: unknown }>) {
  let call = 0;
  const fetchMock = vi.fn((_input: RequestInfo | URL, _init?: RequestInit) => {
    const response = responses[Math.min(call, responses.length - 1)];
    call += 1;
    return Promise.resolve(
      new Response(JSON.stringify(response.body), {
        status: response.status,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
  });
  globalThis.fetch = fetchMock as typeof globalThis.fetch;
  return fetchMock;
}

describe('getWallet in-flight deduplication', () => {
  it('shares one HTTP request across concurrent callers', async () => {
    const fetchMock = mockFetchSequence([
      { status: 200, body: { available: 10000, reserved: 0 } },
    ]);
    const [first, second] = await Promise.all([getWallet(), getWallet()]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(first).toEqual({ availableSatang: 10000, reservedSatang: 0 });
    expect(second).toEqual(first);
  });

  it('issues a fresh request after the previous one settles', async () => {
    const fetchMock = mockFetchSequence([
      { status: 200, body: { available: 10000, reserved: 0 } },
      { status: 200, body: { available: 20000, reserved: 0 } },
    ]);
    const first = await getWallet();
    const second = await getWallet();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(first.availableSatang).toBe(10000);
    expect(second.availableSatang).toBe(20000);
  });

  it('clears the in-flight promise on failure so a retry can succeed', async () => {
    const fetchMock = mockFetchSequence([
      { status: 500, body: { error: { code: 'internal_error', message: 'boom' } } },
      { status: 200, body: { available: 30000, reserved: 0 } },
    ]);
    await expect(getWallet()).rejects.toThrow();
    const retried = await getWallet();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(retried.availableSatang).toBe(30000);
  });
});

describe('getTransactions in-flight deduplication', () => {
  it('shares one HTTP request across concurrent callers', async () => {
    const fetchMock = mockFetchSequence([
      { status: 200, body: { transactions: [{ id: 't1', type: 'topup', amount: 10000 }] } },
    ]);
    const [first, second] = await Promise.all([getTransactions(), getTransactions()]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(first).toEqual(second);
    expect(first).toHaveLength(1);
  });
});
