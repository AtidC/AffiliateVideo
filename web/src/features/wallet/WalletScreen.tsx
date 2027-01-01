import { useCallback, useEffect, useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import { Badge, Button, EmptyState, ErrorState, Icon } from '../../shared/ui';
import { useWallet } from './WalletContext';
import {
  createPromptPayTopup,
  getPaymentIntent,
  getTransactions,
  simulateMockPayment,
  topup,
  type PaymentIntent,
} from './walletRepository';

const presetAmounts = [100, 200, 500, 1000];
const MAX_PROMPTPAY_BAHT = 150000;
const PAYMENT_POLL_INTERVAL_MS = 4000;

const TX_TYPE_LABELS: Record<string, string> = {
  topup: 'เติมเงิน',
  reserve: 'จองยอด',
  capture: 'ตัดจ่ายจริง',
  release: 'คืนยอดจอง',
  refund: 'คืนเงิน',
  adjustment: 'ปรับยอด',
};

function txTypeLabel(type: string): string {
  return TX_TYPE_LABELS[type] ?? type;
}

function txTypeTone(type: string): 'success' | 'warning' | 'danger' | 'neutral' | 'primary' {
  switch (type) {
    case 'topup':
    case 'refund':
      return 'success';
    case 'reserve':
      return 'primary';
    case 'capture':
      return 'warning';
    case 'release':
      return 'neutral';
    default:
      return 'neutral';
  }
}

/// Accepts only relative paths starting with a single "/" to prevent open
/// redirects (rejects "//", "http://", and any absolute URL).
function sanitizeReturnTo(raw: string | null): string | null {
  if (!raw || !raw.startsWith('/') || raw.startsWith('//')) return null;
  return raw;
}

function formatCountdown(expiresAt?: string): string | null {
  if (!expiresAt) return null;
  const target = Date.parse(expiresAt);
  if (Number.isNaN(target)) return null;
  const diffSec = Math.max(0, Math.floor((target - Date.now()) / 1000));
  const mm = String(Math.floor(diffSec / 60)).padStart(2, '0');
  const ss = String(diffSec % 60).padStart(2, '0');
  return `${mm}:${ss}`;
}

export function WalletScreen() {
  // The shared WalletContext is the single source of truth for the balance:
  // no duplicate GET /v1/wallet on mount or after a top-up.
  const {
    wallet,
    loading: walletLoading,
    error: walletError,
    refresh: refreshWalletContext,
  } = useWallet();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const returnTo = sanitizeReturnTo(searchParams.get('returnTo'));
  const [transactions, setTransactions] = useState<Record<string, unknown>[]>([]);
  const [txError, setTxError] = useState<string | null>(null);
  const [selectedAmount, setSelectedAmount] = useState(10000);
  const [customAmount, setCustomAmount] = useState('100');
  const [busy, setBusy] = useState(false);
  const [checkingPayment, setCheckingPayment] = useState(false);
  const [simulating, setSimulating] = useState(false);
  const [activeIntent, setActiveIntent] = useState<PaymentIntent | null>(null);
  const [countdown, setCountdown] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [snackbar, setSnackbar] = useState<string | null>(null);

  const loadTransactions = useCallback(async () => {
    setTxError(null);
    try {
      setTransactions(await getTransactions());
    } catch (e) {
      setTxError(e instanceof ApiException ? e.message : 'โหลดรายการไม่สำเร็จ');
    }
  }, []);

  useEffect(() => {
    void loadTransactions();
  }, [loadTransactions]);

  useEffect(() => {
    if (!snackbar) return;
    const timer = window.setTimeout(() => setSnackbar(null), 2500);
    return () => window.clearTimeout(timer);
  }, [snackbar]);

  const finishPaidIntent = useCallback(async () => {
    setActiveIntent(null);
    await Promise.all([refreshWalletContext(), loadTransactions()]);
    setSnackbar('เติมเงินผ่าน PromptPay สำเร็จ');
  }, [refreshWalletContext, loadTransactions]);

  useEffect(() => {
    if (!activeIntent || activeIntent.status !== 'pending' || !activeIntent.expiresAt) {
      setCountdown(null);
      return;
    }
    const tick = () => setCountdown(formatCountdown(activeIntent.expiresAt));
    tick();
    const timer = window.setInterval(tick, 1000);
    return () => window.clearInterval(timer);
  }, [activeIntent]);

  useEffect(() => {
    if (!activeIntent || activeIntent.status !== 'pending') return;
    let cancelled = false;
    let timer: number | undefined;
    const poll = async () => {
      try {
        const latest = await getPaymentIntent(activeIntent.id);
        if (cancelled) return;
        if (latest.status === 'succeeded') {
          await finishPaidIntent();
          return;
        }
        setActiveIntent(latest);
        if (latest.status !== 'pending') return;
      } catch {
        // Keep polling gently on transient network errors.
      }
      if (!cancelled) {
        timer = window.setTimeout(() => void poll(), PAYMENT_POLL_INTERVAL_MS);
      }
    };
    timer = window.setTimeout(() => void poll(), PAYMENT_POLL_INTERVAL_MS);
    return () => {
      cancelled = true;
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [activeIntent?.id, activeIntent?.status, finishPaidIntent]);

  async function handleCheckPaymentNow() {
    if (!activeIntent) return;
    setCheckingPayment(true);
    try {
      const latest = await getPaymentIntent(activeIntent.id);
      if (latest.status === 'succeeded') {
        await finishPaidIntent();
      } else {
        setActiveIntent(latest);
      }
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'ตรวจสอบสถานะไม่สำเร็จ');
    } finally {
      setCheckingPayment(false);
    }
  }

  async function handleSimulate(status: 'successful' | 'failed') {
    if (!activeIntent) return;
    setSimulating(true);
    try {
      const updated = await simulateMockPayment(activeIntent.id, status);
      if (updated.status === 'succeeded') {
        await finishPaidIntent();
      } else {
        setActiveIntent(updated);
      }
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'จำลองสถานะไม่สำเร็จ');
    } finally {
      setSimulating(false);
    }
  }

  async function handleTopup() {
    const amount = Number.parseInt(customAmount, 10) || 0;
    if (amount < 100) {
      setError('จำนวนเงินขั้นต่ำ ฿100');
      return;
    }
    if (amount > MAX_PROMPTPAY_BAHT) {
      setError('ยอดเติมเงินผ่าน PromptPay สูงสุด ฿150,000 ต่อครั้ง');
      return;
    }
    const idempotencyKey = `topup-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    setBusy(true);
    setError(null);
    try {
      const intent = await createPromptPayTopup({
        amountSatang: amount * 100,
        idempotencyKey,
      });
      setActiveIntent(intent);
    } catch (e) {
      if (e instanceof ApiException && e.statusCode === 503 && e.code === 'provider_not_configured') {
        try {
          await topup({
            amountSatang: amount * 100,
            idempotencyKey,
          });
          await Promise.all([refreshWalletContext(), loadTransactions()]);
          setSnackbar('เติมเงินสำเร็จ');
          return;
        } catch (fallbackErr) {
          setError(fallbackErr instanceof ApiException ? fallbackErr.message : 'เติมเงินไม่สำเร็จ');
          return;
        }
      }
      setError(e instanceof ApiException ? e.message : 'เติมเงินไม่สำเร็จ');
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="app-content">
        {returnTo && (
          <div
            className="card tight"
            style={{
              width: '100%',
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              justifyContent: 'space-between',
              marginBottom: 16,
            }}
          >
            <span className="small">เติมเงินเสร็จแล้ว กลับไปหน้าเดิมได้ทันที</span>
            <button
              type="button"
              className="btn btn-outline"
              onClick={() => navigate(returnTo)}
            >
              กลับไปหน้าเดิม
            </button>
          </div>
        )}
        <div className="wallet-grid">
        <div>
        <div className="card">
          <div className="muted">ยอดเงินที่ใช้ได้</div>
          {walletError && wallet === null ? (
            <ErrorState
              title="โหลดยอดเงินไม่สำเร็จ"
              description={walletError}
              onRetry={() => void refreshWalletContext()}
            />
          ) : walletLoading && wallet === null ? (
            <div style={{ padding: 12 }}>
              <span className="spinner" />
            </div>
          ) : wallet === null ? null : (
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

        <Button
          variant="primary"
          style={{ marginTop: 12 }}
          loading={busy}
          onClick={() => void handleTopup()}
        >
          ดำเนินการเติมเงิน
        </Button>
        </div>

        <div>
        <strong className="wallet-section-title">รายการล่าสุด</strong>
        <div style={{ marginTop: 8 }}>
          {txError ? (
            <ErrorState
              title="โหลดรายการไม่สำเร็จ"
              description={txError}
              onRetry={() => void loadTransactions()}
            />
          ) : transactions.length === 0 ? (
            <EmptyState title="ยังไม่มีรายการ" description="รายการธุรกรรมจะแสดงที่นี่หลังเติมเงินหรือสร้างวิดีโอ" />
          ) : (
            [...transactions].reverse().map((tx, i) => {
              const type = String(tx.type ?? '');
              return (
                <div className="card tight" key={i}>
                  <div className="row between">
                    <div>
                      <div>{String(tx.description ?? '')}</div>
                      <div className="muted small" style={{ marginTop: 2 }}>
                        <Badge tone={txTypeTone(type)}>{txTypeLabel(type)}</Badge>
                      </div>
                    </div>
                    <div className="tabular-nums" style={{ fontWeight: 600 }}>
                      {formatSatang(Number(tx.amount ?? 0))}
                    </div>
                  </div>
                </div>
              );
            })
          )}
        </div>
        </div>
        </div>
      </div>
      {activeIntent && (
        <div
          className="promptpay-modal-overlay"
          role="dialog"
          aria-modal="true"
          aria-label="สแกน QR PromptPay"
        >
          <div className="promptpay-modal">
            <div className="promptpay-modal__head">
              <strong>สแกน QR PromptPay</strong>
              <button
                type="button"
                className="icon-button"
                aria-label="ปิดหน้าต่าง"
                onClick={() => setActiveIntent(null)}
              >
                <Icon name="x" size={18} />
              </button>
            </div>
            <div className="promptpay-modal__amount tabular-nums">
              {formatSatang(activeIntent.amount)}
            </div>
            {activeIntent.qrImageUrl ? (
              <img
                src={activeIntent.qrImageUrl}
                alt="PromptPay QR Code"
                className="promptpay-modal__qr"
              />
            ) : (
              <div className="promptpay-modal__qr-empty muted small">
                ไม่พบรูป QR Code กรุณาลองสร้างรายการใหม่อีกครั้ง
              </div>
            )}
            {countdown && activeIntent.status === 'pending' && (
              <div className="muted small tabular-nums">
                QR หมดอายุใน {countdown}
              </div>
            )}
            {activeIntent.status === 'pending' && (
              <div className="promptpay-modal__status">
                <span className="spinner" />
                <span>กำลังรอการยืนยันยอดชำระอัตโนมัติ...</span>
              </div>
            )}
            {activeIntent.status === 'expired' && (
              <div className="promptpay-modal__warn small">
                QR Code หมดอายุแล้ว กรุณาสร้างรายการใหม่
              </div>
            )}
            {activeIntent.status === 'failed' && (
              <div className="danger small">
                การชำระเงินไม่สำเร็จ กรุณาลองใหม่อีกครั้ง
              </div>
            )}
            <div className="promptpay-modal__actions">
              {activeIntent.status === 'pending' ? (
                <Button
                  variant="outline"
                  loading={checkingPayment}
                  onClick={() => void handleCheckPaymentNow()}
                >
                  ตรวจสอบสถานะตอนนี้
                </Button>
              ) : (
                <Button variant="primary" onClick={() => setActiveIntent(null)}>
                  ปิดหน้าต่าง
                </Button>
              )}
            </div>
            {activeIntent.provider === 'omise_mock' && activeIntent.status === 'pending' && (
              <div className="promptpay-modal__mock">
                <Button
                  variant="primary"
                  size="sm"
                  loading={simulating}
                  onClick={() => void handleSimulate('successful')}
                >
                  จำลองชำระเงินสำเร็จ
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  loading={simulating}
                  onClick={() => void handleSimulate('failed')}
                >
                  จำลองไม่สำเร็จ
                </Button>
              </div>
            )}
          </div>
        </div>
      )}
      {snackbar && <div className="snackbar">{snackbar}</div>}
    </>
  );
}