import { useEffect, useRef, useState } from 'react';
import { Button, Icon } from '../../../shared/ui';

interface ThinkingStage {
  title: string;
  desc: string;
}

const THINKING_STAGES: ThinkingStage[] = [
  {
    title: 'เตรียมข้อมูลสินค้าและรูปอ้างอิง',
    desc: 'รวบรวมชื่อสินค้า สเปกที่ยืนยันแล้ว และรูป @Image ที่คุณเลือก',
  },
  {
    title: 'วิเคราะห์จุดขายและวางโครงเรื่อง Reels',
    desc: 'เลือกมุมเล่าเรื่องแบบ Soft-sell ที่เข้ากับกลุ่มเป้าหมายไทย',
  },
  {
    title: 'เขียนบทพูดภาษาไทยและไทม์ไลน์แต่ละช็อต',
    desc: 'จัดจังหวะเวลา พูดธรรมชาติ และไม่ยัดเนื้อหาแน่นเกินไป',
  },
  {
    title: 'ตรวจเช็กกฎฟิสิกส์และความสมจริง',
    desc: 'ล็อกจำนวนวัตถุ การจับสินค้า และ Action–Speech Separation',
  },
];

const REASSURE_AFTER_MS = 45000;

function formatElapsed(ms: number): string {
  const totalSeconds = Math.floor(ms / 1000);
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`;
}

interface AiThinkingViewProps {
  referenceImages: string[];
  productTitle: string;
  onCancel: () => void;
}

export function AiThinkingView({
  referenceImages,
  productTitle,
  onCancel,
}: AiThinkingViewProps) {
  const [elapsedMs, setElapsedMs] = useState(0);
  const startRef = useRef(Date.now());

  useEffect(() => {
    startRef.current = Date.now();
    setElapsedMs(0);
    const timer = window.setInterval(() => {
      setElapsedMs(Date.now() - startRef.current);
    }, 1000);
    return () => window.clearInterval(timer);
  }, []);

  const elapsedSeconds = Math.floor(elapsedMs / 1000);
  let activeIndex = 0;
  if (elapsedSeconds >= 45) activeIndex = 3;
  else if (elapsedSeconds >= 22) activeIndex = 2;
  else if (elapsedSeconds >= 8) activeIndex = 1;

  const progressPct = Math.min(94, 14 + Math.round((elapsedSeconds / 75) * 80));

  return (
    <section className="ai-thinking" aria-label="สถานะการสร้าง Video Prompt">
      {/* Header: emblem + heading + elapsed timer pill */}
      <div className="ai-thinking__top">
        <div className="ai-thinking__intro">
          <div className="ai-thinking__emblem-wrap" aria-hidden="true">
            <span className="ai-thinking__emblem-ping" />
            <span className="ai-thinking__emblem">
              <Icon name="sparkles" size={28} />
            </span>
          </div>
          <div className="ai-thinking__heading-group">
            <h2 className="ai-thinking__heading">
              AI Creative Director กำลังคิดและเขียน Video Prompt...
            </h2>
            <p className="ai-thinking__hint">
              ปกติใช้เวลาประมาณ <strong>30–90 วินาที</strong> เพื่อวางโครงเรื่องและตรวจความสมจริงของทุกช็อต
            </p>
          </div>
        </div>

        <div className="ai-thinking__timer" role="timer" aria-live="off">
          <span className="ai-thinking__timer-dot" aria-hidden="true" />
          <span className="ai-thinking__timer-label">ผ่านไปแล้ว</span>
          <span className="ai-thinking__timer-value tabular-nums">
            {formatElapsed(elapsedMs)}
          </span>
        </div>
      </div>

      {/* Smooth progress bar */}
      <div className="ai-thinking__progress">
        <div className="ai-thinking__progress-track">
          <div
            className="ai-thinking__progress-fill"
            style={{ width: `${progressPct}%` }}
          />
        </div>
        <div className="ai-thinking__progress-meta">
          <span>กำลังดำเนินการขั้นที่ {activeIndex + 1} จาก {THINKING_STAGES.length}</span>
          <span>ไม่ต้องรีเฟรชหน้าเว็บ — ระบบกำลังรอคำตอบจาก AI</span>
        </div>
      </div>

      {/* 4-Stage Thinking Stepper cards */}
      <div className="ai-thinking__steps">
        {THINKING_STAGES.map((stage, index) => {
          const done = index < activeIndex;
          const active = index === activeIndex;
          const status = done ? 'done' : active ? 'active' : 'pending';
          return (
            <div
              key={stage.title}
              className={`ai-thinking__step ai-thinking__step--${status}`}
            >
              <div className="ai-thinking__step-left">
                <span className="ai-thinking__step-icon" aria-hidden="true">
                  {done ? (
                    <Icon name="check" size={14} />
                  ) : active ? (
                    <span className="ai-thinking__step-spinner" />
                  ) : (
                    index + 1
                  )}
                </span>
                <div className="ai-thinking__step-copy">
                  <div className="ai-thinking__step-title">{stage.title}</div>
                  <div className="ai-thinking__step-desc">{stage.desc}</div>
                </div>
              </div>
              <span className="ai-thinking__step-badge">
                {done ? 'เสร็จแล้ว' : active ? 'กำลังคิด...' : 'รอคิว'}
              </span>
            </div>
          );
        })}
      </div>

      {/* Long-wait reassurance banner (> 45s) */}
      {elapsedMs >= REASSURE_AFTER_MS && (
        <div className="ai-thinking__reassure" role="status">
          <span className="ai-thinking__reassure-icon" aria-hidden="true">
            <Icon name="clock" size={16} />
          </span>
          <div>
            <div className="ai-thinking__reassure-title">
              AI กำลังคิดละเอียดขึ้นอีกนิดหนึ่ง (เกิน 45 วินาทีแล้ว)
            </div>
            <div className="ai-thinking__reassure-desc">
              โมเดลกำลังขัดเกลาจังหวะบทพูดภาษาไทยและตรวจเช็กความต่อเนื่องของวัตถุ — อีกไม่นานจะพร้อมให้ตรวจสอบครับ
            </div>
          </div>
        </div>
      )}

      {/* Context Anchor (real Shopee product & selected images only) */}
      {(referenceImages.length > 0 || productTitle.length > 0) && (
        <div className="ai-thinking__context">
          <div className="ai-thinking__context-main">
            {referenceImages.length > 0 && (
              <div className="ai-thinking__thumbs" aria-label="รูปสินค้าที่เลือก">
                {referenceImages.slice(0, 4).map((image, index) => (
                  <img
                    key={`${image}-${index}`}
                    src={image}
                    alt={`รูปสินค้าอ้างอิง ${index + 1}`}
                    loading="lazy"
                  />
                ))}
              </div>
            )}
            {productTitle.length > 0 && (
              <div className="ai-thinking__context-text">
                <div className="ai-thinking__context-label">สินค้าที่ AI กำลังวิเคราะห์อยู่</div>
                <div className="ai-thinking__product">{productTitle}</div>
              </div>
            )}
          </div>
          <span className="ai-thinking__context-pill">
            {referenceImages.length} รูปอ้างอิง
          </span>
        </div>
      )}

      {/* Footer control */}
      <div className="ai-thinking__footer">
        <Button
          variant="outline"
          size="md"
          className="ai-thinking__cancel"
          onClick={onCancel}
        >
          ยกเลิกและกลับไปแก้ข้อมูล
        </Button>
      </div>
    </section>
  );
}
