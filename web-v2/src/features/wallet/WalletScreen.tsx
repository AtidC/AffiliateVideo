import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { useAuth } from '../../core/auth/AuthContext';
import { formatSatang } from '../../core/utils/money';
import { Badge, Button, EmptyState, ErrorState, Icon } from '../../shared/ui';
import { listCharacters, type CharacterAssetView } from '../characters/charactersRepository';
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
    default:
      return 'neutral';
  }
}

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
  const {
    wallet,
    loading: walletLoading,
    error: walletError,
    refresh: refreshWalletContext,
  } = useWallet();
  const { authEnabled, user, signOut } = useAuth();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const returnTo = sanitizeReturnTo(searchParams.get('returnTo'));
  const [transactions, setTransactions] = useState<Record<string, unknown>[]>([]);
  const [txError, setTxError] = useState<string | null>(null);
  const [characters, setCharacters] = useState<CharacterAssetView[]>([]);
  const [showTopupSheet, setShowTopupSheet] = useState(false);
  const [showTxSheet, setShowTxSheet] = useState(false);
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
    const controller = new AbortController();
    void listCharacters(controller.signal)
      .then((res) => setCharacters(res))
      .catch(() => {});
    return () => controller.abort();
  }, [loadTransactions]);

  useEffect(() => {
    if (returnTo) setShowTopupSheet(true);
  }, [returnTo]);

  useEffect(() => {
    if (!snackbar) return;
    const timer = window.setTimeout(() => setSnackbar(null), 2500);
    return () => window.clearTimeout(timer);
  }, [snackbar]);

  const finishPaidIntent = useCallback(async () => {
    setActiveIntent(null);
    setShowTopupSheet(false);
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
        // Keep polling gently.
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
          await topup({ amountSatang: amount * 100, idempotencyKey });
          await Promise.all([refreshWalletContext(), loadTransactions()]);
          setShowTopupSheet(false);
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
    <div className="m-scroll m-scroll--with-nav">
      {returnTo && (
        <div className="m-sync-card" style={{ justifyContent: 'space-between', marginBottom: 12 }}>
          <span style={{ fontSize: 12 }}>เติมเงินเสร็จแล้วกลับหน้าเดิมได้</span>
          <button type="button" className="m-pill-btn" onClick={() => navigate(returnTo)}>
            กลับ
          </button>
        </div>
      )}

      <div className="m-wallet-card">
        <div>
          <div style={{ fontSize: 12, color: '#9898a0' }}>ยอดเงินคงเหลือ</div>
          {walletError && wallet === null ? (
            <button
              type="button"
              style={{ color: '#ff4d4f', background: 'none', border: 'none', padding: 0, marginTop: 4, fontSize: 12, cursor: 'pointer' }}
              onClick={() => void refreshWalletContext()}
            >
              โหลดยอดไม่สำเร็จ · ลองใหม่
            </button>
          ) : walletLoading && wallet === null ? (
            <div className="m-wallet-amt">...</div>
          ) : (
            <div className="m-wallet-amt">{formatSatang(wallet?.availableSatang ?? 0)}</div>
          )}
          {wallet && wallet.reservedSatang > 0 && (
            <div style={{ fontSize: 11, color: '#9898a0', marginTop: 2 }}>
              จองไว้ {formatSatang(wallet.reservedSatang)}
            </div>
          )}
        </div>
        <button
          type="button"
          className="m-pill-btn primary"
          onClick={() => {
            setError(null);
            setShowTopupSheet(true);
          }}
        >
          + เติมเงิน
        </button>
      </div>

      <div className="m-section-head">
        ตัวละครของฉัน <span>{characters.length} คน</span>
      </div>
      <div className="m-avatar-row" style={{ marginBottom: 14 }}>
        {characters.map((c) => (
          <Link
            key={c.id}
            to="/characters"
            className="m-avatar-item"
            style={{ textDecoration: 'none' }}
          >
            <span className="m-avatar-circle">
              <img src={c.sourceUri} alt={c.name} loading="lazy" />
            </span>
            <span>{c.name}</span>
          </Link>
        ))}
        <Link to="/characters" className="m-avatar-item" style={{ textDecoration: 'none' }}>
          <span className="m-avatar-circle">+</span>
          <span>เพิ่ม</span>
        </Link>
      </div>

      <div className="m-menu-list">
        <button type="button" className="m-menu-item" onClick={() => setShowTxSheet(true)}>
          <span>ประวัติการใช้เงิน</span>
          <span style={{ color: '#9898a0' }}>›</span>
        </button>
        <Link to="/characters" className="m-menu-item">
          <span>ตัวละคร &amp; Consent ใบหน้า/เสียง</span>
          <span style={{ color: '#9898a0' }}>›</span>
        </Link>
        {authEnabled && user && (
          <button type="button" className="m-menu-item" onClick={signOut}>
            <span style={{ color: '#ff4d4f' }}>ออกจากระบบ</span>
            <span style={{ fontSize: 12, color: '#9898a0' }}>{user.email}</span>
          </button>
        )}
      </div>

      {showTopupSheet && (
        <div
          className="m-sheet-backdrop"
          onClick={(e) => {
            if (e.target === e.currentTarget && !busy) setShowTopupSheet(false);
          }}
        >
          <div className="m-sheet">
            <div className="m-sheet__grab" />
            <div className="m-sheet__head">
              <span>เติมเงิน PromptPay</span>
              <button
                type="button"
                className="m-icon-btn plain"
                aria-label="ปิด"
                onClick={() => setShowTopupSheet(false)}
              >
                <Icon name="x" size={18} />
              </button>
            </div>
            <div className="m-sheet__body">
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 8 }}>
                {presetAmounts.map((amount) => (
                  <button
                    key={amount}
                    type="button"
                    className={`m-pill-btn${selectedAmount === amount * 100 ? ' primary' : ''}`}
                    onClick={() => {
                      setSelectedAmount(amount * 100);
                      setCustomAmount(String(amount));
                    }}
                  >
                    ฿{amount}
                  </button>
                ))}
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <span style={{ fontWeight: 700 }}>฿</span>
                <input
                  id="topup-amount"
                  className="m-field-input"
                  inputMode="numeric"
                  value={customAmount}
                  onChange={(e) => setCustomAmount(e.target.value)}
                  placeholder="ขั้นต่ำ 100"
                />
              </div>
              {error && <div style={{ color: '#ff4d4f', fontSize: 12 }}>{error}</div>}
              <Button variant="primary" size="lg" fullWidth loading={busy} onClick={() => void handleTopup()}>
                สร้าง QR PromptPay
              </Button>
            </div>
          </div>
        </div>
      )}

      {showTxSheet && (
        <div
          className="m-sheet-backdrop"
          onClick={(e) => {
            if (e.target === e.currentTarget) setShowTxSheet(false);
          }}
        >
          <div className="m-sheet">
            <div className="m-sheet__grab" />
            <div className="m-sheet__head">
              <span>ประวัติการใช้เงิน</span>
              <button
                type="button"
                className="m-icon-btn plain"
                aria-label="ปิด"
                onClick={() => setShowTxSheet(false)}
              >
                <Icon name="x" size={18} />
              </button>
            </div>
            <div className="m-sheet__body">
              {txError ? (
                <ErrorState title="โหลดรายการไม่สำเร็จ" description={txError} onRetry={() => void loadTransactions()} />
              ) : transactions.length === 0 ? (
                <EmptyState title="ยังไม่มีรายการ" description="รายการธุรกรรมจะแสดงที่นี่" />
              ) : (
                [...transactions].reverse().map((tx, i) => {
                  const type = String(tx.type ?? '');
                  return (
                    <div className="m-sync-card" key={i} style={{ marginBottom: 4, justifyContent: 'space-between' }}>
                      <div style={{ minWidth: 0 }}>
                        <div style={{ fontSize: 13, fontWeight: 600 }}>{String(tx.description ?? '')}</div>
                        <div style={{ marginTop: 4 }}>
                          <Badge tone={txTypeTone(type)}>{txTypeLabel(type)}</Badge>
                        </div>
                      </div>
                      <strong className="tabular-nums" style={{ fontSize: 13 }}>
                        {formatSatang(Number(tx.amount ?? 0))}
                      </strong>
                    </div>
                  );
                })
              )}
            </div>
          </div>
        </div>
      )}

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
              <img src={activeIntent.qrImageUrl} alt="PromptPay QR Code" className="promptpay-modal__qr" />
            ) : (
              <div className="promptpay-modal__qr-empty muted small">
                ไม่พบรูป QR Code กรุณาลองสร้างรายการใหม่
              </div>
            )}
            {countdown && activeIntent.status === 'pending' && (
              <div className="muted small tabular-nums">QR หมดอายุใน {countdown}</div>
            )}
            {activeIntent.status === 'pending' && (
              <div className="promptpay-modal__status">
                <span className="spinner" />
                <span>กำลังรอการยืนยันยอดชำระ...</span>
              </div>
            )}
            {activeIntent.status === 'expired' && (
              <div className="promptpay-modal__warn small">QR Code หมดอายุแล้ว กรุณาสร้างรายการใหม่</div>
            )}
            {activeIntent.status === 'failed' && (
              <div className="danger small">การชำระเงินไม่สำเร็จ กรุณาลองใหม่</div>
            )}
            <div className="promptpay-modal__actions">
              {activeIntent.status === 'pending' ? (
                <Button variant="outline" loading={checkingPayment} onClick={() => void handleCheckPaymentNow()}>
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
                <Button variant="primary" size="sm" loading={simulating} onClick={() => void handleSimulate('successful')}>
                  จำลองชำระเงินสำเร็จ
                </Button>
                <Button variant="outline" size="sm" loading={simulating} onClick={() => void handleSimulate('failed')}>
                  จำลองไม่สำเร็จ
                </Button>
              </div>
            )}
          </div>
        </div>
      )}

      {snackbar && <div className="snackbar">{snackbar}</div>}
    </div>
  );
}
