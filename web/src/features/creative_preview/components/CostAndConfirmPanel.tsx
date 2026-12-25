import { useLocation, useNavigate } from 'react-router-dom';
import { Banner, Button, Icon } from '../../../shared/ui';
import { formatSatang } from '../../../core/utils/money';
import { useWallet, type WalletContextValue } from '../../wallet/WalletContext';

interface CostAndConfirmPanelProps {
  estimateSatang: number;
  estimateReady: boolean;
  durationSeconds: number;
  resolution: '480p' | '720p';
  onDurationChange: (seconds: number) => void;
  onResolutionChange: (resolution: '480p' | '720p') => void;
  onConfirm: () => void;
  confirming: boolean;
  promptReady: boolean;
  blockedByLint: boolean;
}

export function CostAndConfirmPanel({
  estimateSatang,
  estimateReady,
  durationSeconds,
  resolution,
  onDurationChange,
  onResolutionChange,
  onConfirm,
  confirming,
  promptReady,
  blockedByLint,
}: CostAndConfirmPanelProps) {
  const wallet: WalletContextValue = useWallet();
  const navigate = useNavigate();
  const location = useLocation();
  const { wallet: balance, loading, error, refresh } = wallet;
  const insufficient =
    balance !== null && estimateReady && balance.availableSatang < estimateSatang;
  const missing =
    balance === null && estimateReady
      ? estimateSatang
      : Math.max(0, estimateSatang - (balance?.availableSatang ?? 0));
  const remaining = (balance?.availableSatang ?? 0) - estimateSatang;
  const canConfirm =
    promptReady &&
    estimateReady &&
    !confirming &&
    !insufficient &&
    balance !== null &&
    !blockedByLint;

  const returnTo = encodeURIComponent(location.pathname || '/creative');

  return (
    <aside className="studio-cost" aria-label="ตั้งค่าและยืนยันการสร้างวิดีโอ">
      <div className="studio-cost__header">
        <h3 className="studio-cost__title">ตั้งค่า &amp; ประมาณการราคา</h3>
        <span className="studio-cost__spec-pill">9:16 · เสียงไทย</span>
      </div>

      <div className="studio-cost__settings">
        <div>
          <div className="studio-cost__label">ความละเอียดวิดีโอ</div>
          <div className="studio-cost__res-grid" role="radiogroup" aria-label="ความละเอียด">
            <button
              type="button"
              className={`studio-cost__res-card${resolution === '480p' ? ' active' : ''}`}
              aria-pressed={resolution === '480p'}
              onClick={() => onResolutionChange('480p')}
            >
              <div className="studio-cost__res-name">480p</div>
              <div className="studio-cost__res-desc">ประหยัด</div>
            </button>
            <button
              type="button"
              className={`studio-cost__res-card${resolution === '720p' ? ' active' : ''}`}
              aria-pressed={resolution === '720p'}
              onClick={() => onResolutionChange('720p')}
            >
              <div className="studio-cost__res-name">720p</div>
              <div className="studio-cost__res-desc">คมชัด</div>
            </button>
          </div>
        </div>

        <div>
          <div className="studio-cost__duration-head">
            <span className="studio-cost__label" style={{ margin: 0 }}>
              ความยาววิดีโอ (2–45 วินาที)
            </span>
            <span className="studio-cost__duration-readout tabular-nums">
              {durationSeconds} วินาที
            </span>
          </div>
          <input
            className="studio-range"
            type="range"
            min={2}
            max={45}
            value={durationSeconds}
            onChange={(e) => onDurationChange(Number(e.target.value))}
            aria-label="ความยาววิดีโอเป็นวินาที"
          />
          <div className="studio-cost__ticks tabular-nums">
            <span>2 วิ</span>
            <span>15 วิ</span>
            <span>30 วิ</span>
            <span>45 วิ</span>
          </div>
          <div className="studio-cost__duration-input">
            <span>ระบุตัวเลข:</span>
            <input
              type="number"
              min={2}
              max={45}
              value={durationSeconds}
              onChange={(e) => onDurationChange(Number(e.target.value))}
              aria-label="ความยาววิดีโอเป็นวินาที (ตัวเลข)"
            />
            <span>วินาที</span>
          </div>
        </div>
      </div>

      <hr className="studio-cost__divider" />

      <div className="studio-cost__breakdown">
        <div className="studio-cost__row">
          <span className="studio-cost__row-label">
            สร้างวิดีโอ R2V ({resolution} · {durationSeconds} วิ)
          </span>
          <span className="studio-cost__value studio-cost__value--strong">
            {estimateReady ? formatSatang(estimateSatang) : '—'}
          </span>
        </div>
        <div className="studio-cost__row studio-cost__row--muted">
          <span>ค่าสร้างภาพ (v1 ไม่ใช้ Image Gen)</span>
          <span className="studio-cost__value">฿0.00</span>
        </div>

        <div className="studio-cost__wallet-divider">
          <div className="studio-cost__row">
            <span className="studio-cost__wallet-label">
              <span className="studio-cost__live-dot" aria-hidden="true" />
              Wallet จริง (Backend)
            </span>
            <span className="studio-cost__value studio-cost__value--strong">
              {loading && balance === null
                ? 'กำลังโหลด...'
                : error !== null && balance === null
                  ? 'เชื่อมต่อไม่ได้'
                  : balance !== null
                    ? formatSatang(balance.availableSatang)
                    : '—'}
            </span>
          </div>
          {error !== null && balance === null && (
            <Button variant="ghost" size="sm" onClick={() => void refresh()}>
              โหลดยอดใหม่
            </Button>
          )}
          <div className="studio-cost__row studio-cost__row--total">
            <span>คงเหลือโดยประมาณ</span>
            <span
              className={`studio-cost__value${remaining < 0 ? ' studio-cost__value--negative' : ' studio-cost__value--positive'}`}
            >
              {balance !== null && estimateReady ? formatSatang(remaining) : '—'}
            </span>
          </div>
        </div>
      </div>

      {insufficient && (
        <div className="studio-cost__shortfall" role="alert">
          <div className="studio-cost__shortfall-head">
            <Icon name="alertTriangle" size={16} />
            <div>
              <div className="studio-cost__shortfall-title">
                ยอดเงินไม่พอ ขาดอีก {formatSatang(missing)}
              </div>
              <div className="studio-cost__shortfall-desc">
                เติมเงินแล้วกลับมาหน้านี้ได้ทันทีโดยข้อมูลไม่หาย
              </div>
            </div>
          </div>
          <button
            type="button"
            className="studio-cost__shortfall-btn"
            onClick={() => navigate(`/wallet?returnTo=${returnTo}`)}
          >
            เติมเงินแล้วกลับมาหน้านี้ →
          </button>
        </div>
      )}

      {blockedByLint && (
        <Banner
          tone="danger"
          title="ต้องแก้ข้อผิดพลาดก่อนส่ง"
          description="แก้ข้อผิดพลาดระดับ Error ในการ์ด Prompt Preflight QA ก่อน (เช่น Prompt เกิน 25,000 ตัวอักษร หรือยังไม่ได้เลือกรูปอ้างอิง 1–49 รูป)"
        />
      )}

      <Button
        variant="primary"
        size="lg"
        fullWidth
        data-testid="confirmGenerateButton"
        disabled={!canConfirm}
        loading={confirming}
        onClick={onConfirm}
      >
        <Icon name="play" size={16} />
        ยืนยันและเริ่ม Generate
      </Button>
      <p className="studio-cost__footnote">
        {promptReady
          ? 'ปุ่มเดียวจบ: อนุมัติ Prompt + จองเงินแบบ Atomic + ส่งสร้าง R2V · คืนส่วนต่างอัตโนมัติหากใช้จริงน้อยกว่าประมาณการ'
          : 'ตรวจสอบ Prompt และรูปอ้างอิงให้เรียบร้อยก่อนยืนยัน'}
      </p>
    </aside>
  );
}
