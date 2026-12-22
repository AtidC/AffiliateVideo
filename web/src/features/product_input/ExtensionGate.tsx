import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { createShopeeExtensionBridge } from './extensionBridge';

/// Web-only first-run gate: checks for the Shopee Extractor extension and
/// blocks navigation until it is installed.
export function ExtensionGate({ children }: { children: ReactNode }) {
  const [installed, setInstalled] = useState<boolean | null>(null);
  const timerRef = useRef<number | null>(null);

  const check = useCallback(async () => {
    try {
      const ok = await createShopeeExtensionBridge().isInstalled();
      setInstalled(ok);
      if (!ok) {
        timerRef.current = window.setTimeout(() => void check(), 2000);
      }
    } catch {
      setInstalled(false);
      timerRef.current = window.setTimeout(() => void check(), 2000);
    }
  }, []);

  useEffect(() => {
    void check();
    return () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    };
  }, [check]);

  if (installed === null) {
    return (
      <div className="center-screen">
        <span className="spinner large" />
      </div>
    );
  }
  if (installed) return <>{children}</>;

  return (
    <>
      {children}
      <ExtensionGateOverlay onCheck={() => void check()} />
    </>
  );
}

function ExtensionGateOverlay({ onCheck }: { onCheck: () => void }) {
  const [checking, setChecking] = useState(false);

  function handleCheck() {
    setChecking(true);
    onCheck();
    window.setTimeout(() => setChecking(false), 600);
  }

  return (
    <div className="gate-overlay">
      <div className="gate-card">
        <div className="row" style={{ marginBottom: 8 }}>
          <span style={{ color: 'var(--primary)', fontSize: 20 }}>🧩</span>
          <strong style={{ fontSize: 16 }}>
            ติดตั้ง Extension ก่อนใช้งานครั้งแรก
          </strong>
        </div>
        <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: '0 0 16px' }}>
          แอปดึงข้อมูลสินค้าจากหน้า Shopee ที่คุณเปิดค้างไว้ ผ่าน AffiliateVideo
          Shopee Extractor — ติดตั้งครั้งเดียว ครั้งต่อไประบบทำงานอัตโนมัติทั้งหมด
        </p>
        <strong>ขั้นตอนติดตั้ง:</strong>
        <div style={{ marginTop: 8 }}>
          <GateStep step={1} text="เปิด chrome://extensions ในแท็บใหม่" />
          <GateStep step={2} text="เปิด Developer mode (มุมขวาบน)" />
          <GateStep
            step={3}
            text="กด Load unpacked แล้วเลือกโฟลเดอร์ extension/ ของโปรเจกต์"
          />
          <GateStep
            step={4}
            text="กลับมาที่แท็บนี้ — กล่องนี้จะหายไปเองเมื่อพบ Extension (ตรวจสอบอัตโนมัติทุก 2 วินาที)"
          />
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
          <button type="button" className="btn btn-outline" onClick={handleCheck}>
            ตรวจสอบเดี๋ยวนี้
          </button>
        </div>
      </div>
    </div>
  );
}

function GateStep({ step, text }: { step: number; text: string }) {
  return (
    <div className="gate-step">
      <span className="num">{step}</span>
      <span>{text}</span>
    </div>
  );
}
