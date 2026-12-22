import { useCallback, useEffect, useState } from 'react';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import {
  getTransactions,
  getWallet,
  topup,
  type WalletSummary,
} from './walletRepository';

const presetAmounts = [100, 200, 500, 1000];

export function WalletScreen() {
  const [wallet, setWallet] = useState<WalletSummary | null>(null);
  const [walletError, setWalletError] = useState<string | null>(null);
  const [transactions, setTransactions] = useState<Record<string, unknown>[]>([]);
  const [txError, setTxError] = useState<string | null>(null);
  const [selectedAmount, setSelectedAmount] = useState(10000);
  const [customAmount, setCustomAmount] = useState('100');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [snackbar, setSnackbar] = useState<string | null>(null);

  const loadWallet = useCallback(async () => {
    setWalletError(null);
    try {
      setWallet(await getWallet());
    } catch (e) {
      setWalletError(e instanceof ApiException ? e.message : 'โหลดยอดเงินไม่สำเร็จ');
    }
  }, []);

  const loadTransactions = useCallback(async () => {
    setTxError(null);
    try {
      setTransactions(await getTransactions());
    } catch (e) {
      setTxError(e instanceof ApiException ? e.message : 'โหลดรายการไม่สำเร็จ');
    }
  }, []);

  useEffect(() => {
    void loadWallet();
    void loadTransactions();
  }, [loadWallet, loadTransactions]);

  useEffect(() => {
    if (!snackbar) return;
    const timer = window.setTimeout(() => setSnackbar(null), 2500);
    return () => window.clearTimeout(timer);
  }, [snackbar]);

  async function handleTopup() {
    const amount = Number.parseInt(customAmount, 10) || 0;
    if (amount < 100) {
      setError('จำนวนเงินขั้นต่ำ ฿100');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await topup({
        amountSatang: amount * 100,
        idempotencyKey: `topup-${Date.now()}`,
      });
      await Promise.all([loadWallet(), loadTransactions()]);
      setSnackbar('เติมเงินสำเร็จ');
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'เติมเงินไม่สำเร็จ');
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="app-bar">
        <h1>กระเป๋าเงินของฉัน</h1>
      </div>
      <div className="app-content">
        <div className="wallet-grid">
        <div>
        <div className="card">
          <div className="muted">ยอดเงินที่ใช้ได้</div>
          {walletError ? (
            <div className="danger" style={{ marginTop: 4 }}>
              {walletError}
            </div>
          ) : wallet === null ? (
            <div style={{ padding: 12 }}>
              <span className="spinner" />
            </div>
          ) : (
            <>
              <div style={{ fontSize: 28, fontWeight: 700, marginTop: 4 }}>
                {formatSatang(wallet.availableSatang)}
              </div>
              {wallet.reservedSatang > 0 && (
                <div className="muted small" style={{ marginTop: 4 }}>
                  ถูกจองไว้ {formatSatang(wallet.reservedSatang)}
                </div>
              )}
            </>
          )}
        </div>

        <strong>เติมเงิน</strong>
        <div className="chip-row" style={{ marginTop: 8 }}>
          {presetAmounts.map((amount) => (
            <button
              key={amount}
              type="button"
              className={`chip${selectedAmount === amount * 100 ? ' selected' : ''}`}
              onClick={() => {
                setSelectedAmount(amount * 100);
                setCustomAmount(String(amount));
              }}
            >
              ฿{amount}
            </button>
          ))}
        </div>

        <div style={{ marginTop: 12 }}>
          <label className="muted small" htmlFor="topup-amount">
            จำนวนเงิน (ขั้นต่ำ ฿100)
          </label>
          <div className="row" style={{ marginTop: 4 }}>
            <span>฿</span>
            <input
              id="topup-amount"
              className="text-field"
              inputMode="numeric"
              value={customAmount}
              onChange={(e) => setCustomAmount(e.target.value)}
            />
          </div>
        </div>

        {error && (
          <div className="danger" style={{ marginTop: 8 }}>
            {error}
          </div>
        )}

        <button
          type="button"
          className="btn btn-primary"
          style={{ marginTop: 12 }}
          disabled={busy}
          onClick={() => void handleTopup()}
        >
          {busy ? <span className="spinner" /> : 'ดำเนินการเติมเงิน'}
        </button>
        </div>

        <div>
        <strong className="wallet-section-title">รายการล่าสุด</strong>
        <div style={{ marginTop: 8 }}>
          {txError ? (
            <div className="danger">{txError}</div>
          ) : transactions.length === 0 ? (
            <div className="muted">ยังไม่มีรายการ</div>
          ) : (
            [...transactions].reverse().map((tx, i) => (
              <div className="card tight" key={i}>
                <div className="row between">
                  <div>
                    <div>{String(tx.description ?? '')}</div>
                    <div className="muted small">{String(tx.type ?? '')}</div>
                  </div>
                  <div>{formatSatang(Number(tx.amount ?? 0))}</div>
                </div>
              </div>
            ))
          )}
        </div>
        </div>
        </div>
      </div>
      {snackbar && <div className="snackbar">{snackbar}</div>}
    </>
  );
}
