import { useCallback, useEffect, useRef, useState } from 'react';
import { Banner } from '../../shared/ui';
import { Button } from '../../shared/ui';
import { Icon } from '../../shared/ui';
import { createShopeeExtensionBridge } from './extensionBridge';

const POLL_INTERVAL_MS = 3000;

/**
 * Non-blocking contextual helper shown only on Product Input while the Shopee
 * Extractor extension is not detected. Never blocks navigation to other pages.
 */
export function ExtensionBanner() {
  const [installed, setInstalled] = useState<boolean | null>(null);
  const [dismissed, setDismissed] = useState(false);
  const [showSteps, setShowSteps] = useState(false);
  const [checking, setChecking] = useState(false);
  const timerRef = useRef<number | null>(null);

  const check = useCallback(async () => {
    try {
      const ok = await createShopeeExtensionBridge().isInstalled();
      setInstalled(ok);
      return ok;
    } catch {
      setInstalled(false);
      return false;
    }
  }, []);

  useEffect(() => {
    let cancelled = false;
    void check().then((ok) => {
      if (cancelled || ok) return;
      timerRef.current = window.setTimeout(function poll() {
        void check().then((found) => {
          if (cancelled || found) return;
          timerRef.current = window.setTimeout(poll, POLL_INTERVAL_MS);
        });
      }, POLL_INTERVAL_MS);
    });
    return () => {
      cancelled = true;
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    };
  }, [check]);

  if (installed === null || installed || dismissed) return null;

  return (
    <div style={{ marginBottom: 16 }}>
      <Banner
        tone="warning"
        icon="puzzle"
        title="ยังไม่ได้เชื่อมต่อ Chrome Extension (ไม่บล็อกการใช้งานหน้าอื่น)"
        description="คุณยังเข้าหน้ากระเป๋าเงิน, โปรเจกต์ และตัวละครได้ปกติ ติดตั้ง Extension เพื่อดึงรูปจากแท็บ Shopee อัตโนมัติ"
        action={
          <Button variant="outline" size="sm" onClick={() => setShowSteps(true)}>
            ดูวิธีติดตั้ง
          </Button>
        }
        onDismiss={() => setDismissed(true)}
      />
      {showSteps && (
        <InstallStepsSheet
          checking={checking}
          onCheck={() => {
            setChecking(true);
            void check().then((ok) => {
              setChecking(false);
              if (ok) setShowSteps(false);
            });
          }}
          onClose={() => setShowSteps(false)}
        />
      )}
    </div>
  );
}

const installSteps = [
  'เปิด chrome://extensions ในแท็บใหม่',
  'เปิด Developer mode (มุมขวาบน)',
  'กด Load unpacked แล้วเลือกโฟลเดอร์ extension/ ของโปรเจกต์',
  'กลับมาที่แท็บนี้ — ระบบจะตรวจสอบและซ่อนแจ้งเตือนเองเมื่อพบ Extension',
];

function InstallStepsSheet(props: {
  checking: boolean;
  onCheck: () => void;
  onClose: () => void;
}) {
  const { checking, onCheck, onClose } = props;
  const overlayRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') onClose();
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  return (
    <div
      ref={overlayRef}
      className="gate-overlay"
      role="dialog"
      aria-modal="true"
      aria-label="วิธีติดตั้ง Chrome Extension"
      onClick={(e) => {
        if (e.target === overlayRef.current) onClose();
      }}
    >
      <div className="gate-card">
        <div className="row" style={{ marginBottom: 8 }}>
          <span style={{ color: 'var(--primary)', display: 'inline-flex' }}>
            <Icon name="puzzle" size={20} />
          </span>
          <strong style={{ fontSize: 16 }}>วิธีติดตั้ง Extension</strong>
        </div>
        <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: '0 0 16px' }}>
          แอปดึงข้อมูลสินค้าจากหน้า Shopee ที่คุณเปิดค้างไว้ ผ่าน AffiliateVideo
          Shopee Extractor — ติดตั้งครั้งเดียว ครั้งต่อไประบบทำงานอัตโนมัติทั้งหมด
        </p>
        <div style={{ marginTop: 8 }}>
          {installSteps.map((text, i) => (
            <div className="gate-step" key={text}>
              <span className="num">{i + 1}</span>
              <span>{text}</span>
            </div>
          ))}
        </div>
        <div className="row between" style={{ marginTop: 16 }}>
          <div className="row">
            {checking && (
              <>
                <span className="spinner" />
                <span className="muted small">กำลังตรวจสอบ...</span>
              </>
            )}
          </div>
          <div className="row">
            <button type="button" className="btn btn-outline" onClick={onClose}>
              ปิด
            </button>
            <button type="button" className="btn btn-primary" onClick={onCheck}>
              ตรวจสอบอีกครั้ง
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
