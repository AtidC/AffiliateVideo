import { useState } from 'react';
import { Icon } from '../../../shared/ui';
import type { StoryboardGridStatus } from '../videoPromptPlan';

interface StoryboardGridCardProps {
  url: string;
  status: StoryboardGridStatus;
  error: string;
  shotCount: number;
  skipWait: boolean;
  onSkipWait: () => void;
}

export function StoryboardGridCard({
  url,
  status,
  error,
  shotCount,
  skipWait,
  onSkipWait,
}: StoryboardGridCardProps) {
  const [lightboxOpen, setLightboxOpen] = useState(false);

  if (status === '' && !url) return null;

  return (
    <section className="m-sb-grid-card" aria-label="Storyboard Grid">
      <div className="m-sb-grid-head">
        <span className="m-sb-grid-title">
          Storyboard Grid
          {shotCount > 0 && <span className="m-sb-badge">{shotCount} ช็อต</span>}
        </span>
        {status === 'ready' && url && (
          <span className="m-sb-grid-note">ใช้เป็น @Image1 สำหรับสร้างวิดีโอ</span>
        )}
      </div>

      {status === 'generating' && (
        <div className="m-sb-grid-loading" role="status" aria-live="polite">
          <span className="m-sb-grid-spinner" aria-hidden="true" />
          <div className="m-sb-grid-loading__copy">
            <strong>กำลังสร้างภาพ Storyboard Grid ({shotCount || 1} ช็อต)...</strong>
            <span>ล็อกหน้าและรูปร่างตัวละครให้ตรงจริงก่อนสร้างวิดีโอ</span>
          </div>
          {!skipWait && (
            <button
              type="button"
              className="m-pill-btn m-sb-grid-skip"
              onClick={onSkipWait}
            >
              ข้าม
            </button>
          )}
        </div>
      )}

      {status === 'ready' && url && (
        <button
          type="button"
          className="m-sb-grid-frame"
          aria-label="ขยายดูภาพ Storyboard Grid"
          onClick={() => setLightboxOpen(true)}
        >
          <img
            src={url}
            alt={`Storyboard Grid ${shotCount} ช็อต`}
            className="m-sb-grid-img"
          />
          <span className="m-sb-grid-zoom-badge">
            <Icon name="eye" size={13} />
            ขยายดู
          </span>
        </button>
      )}

      {status === 'failed' && !url && (
        <div className="m-sb-grid-warn" role="status">
          <span>สร้างภาพ Storyboard Grid ไม่สำเร็จ — ยังสามารถสร้างวิดีโอจากรูปอ้างอิงเดิมได้</span>
          {error && <small className="m-sb-grid-warn__detail">{error}</small>}
        </div>
      )}

      {lightboxOpen && url && (
        <div
          className="m-grid-lightbox"
          role="dialog"
          aria-modal="true"
          aria-label="ภาพ Storyboard Grid ขนาดเต็ม"
          onClick={(e) => {
            if (e.target === e.currentTarget) setLightboxOpen(false);
          }}
        >
          <button
            type="button"
            className="m-grid-lightbox__close"
            aria-label="ปิดภาพขนาดเต็ม"
            onClick={() => setLightboxOpen(false)}
          >
            <Icon name="x" size={20} />
          </button>
          <img
            src={url}
            alt={`Storyboard Grid ${shotCount} ช็อต`}
            className="m-grid-lightbox__img"
          />
        </div>
      )}
    </section>
  );
}
