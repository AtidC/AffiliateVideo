import { useState } from 'react';
import { Button, Icon } from '../../../shared/ui';

const QUICK_CHIPS = [
  'ปรับบทพูดให้เป็นธรรมชาติขึ้น',
  'ลดการใช้มือจับสินค้า',
  'กระชับช็อตให้ไม่แน่นเกินไป',
  'เน้นโทนเล่าเรื่องจริงใจ',
];

interface AiRefineBarProps {
  refining: boolean;
  elapsedMs: number;
  onSubmit: (feedback: string) => void;
  onCancel: () => void;
}

export function AiRefineBar({ refining, elapsedMs, onSubmit, onCancel }: AiRefineBarProps) {
  const [feedback, setFeedback] = useState('');

  function submit() {
    const value = feedback.trim();
    if (value.length === 0) return;
    onSubmit(value);
    setFeedback('');
  }

  const seconds = Math.floor(elapsedMs / 1000);
  const timer = `${String(Math.floor(seconds / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`;

  return (
    <section className="studio-refine" aria-label="AI Feedback Refine">
      <div className="studio-refine__header">
        <div className="studio-refine__title-group">
          <span className="studio-refine__icon" aria-hidden="true">
            <Icon name="sparkles" size={16} />
          </span>
          <div>
            <h3 className="studio-refine__title">ให้ AI ปรับ Prompt ตามคำแนะนำของคุณ</h3>
            <p className="studio-refine__subtitle">
              ใช้ได้ทั้งโหมดอ่านง่ายและ Raw Prompt — พิมพ์ภาษาไทยปกติหรือกดปุ่มลัดด้านล่าง
            </p>
          </div>
        </div>
        <span className="studio-refine__mode-pill">แสดงทั้ง 2 โหมด</span>
      </div>

      <div className="studio-refine__chips">
        {QUICK_CHIPS.map((chip) => (
          <button
            key={chip}
            type="button"
            className="studio-refine__chip"
            disabled={refining}
            onClick={() => setFeedback(chip)}
          >
            {chip}
          </button>
        ))}
      </div>

      {refining && (
        <div className="studio-refine__thinking" role="status">
          <div className="studio-refine__thinking-left">
            <span className="ai-thinking__step-spinner" aria-hidden="true" />
            <span>AI กำลังปรับ Prompt ตามคำแนะนำ...</span>
            <span className="studio-refine__timer tabular-nums">{timer}</span>
          </div>
          <button type="button" className="studio-refine__cancel" onClick={onCancel}>
            ยกเลิก
          </button>
        </div>
      )}

      <div className="studio-refine__input-row">
        <input
          type="text"
          className="studio-refine__input"
          placeholder="เช่น อยากให้ Hook ขึ้นต้นด้วยคำถามสั้น ๆ หรือไม่เอาเพลงประกอบ..."
          value={feedback}
          disabled={refining}
          onChange={(e) => setFeedback(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && feedback.trim().length > 0 && !refining) {
              submit();
            }
          }}
          aria-label="ข้อเสนอแนะสำหรับ AI"
        />
        <Button
          variant="outline"
          size="md"
          className="studio-refine__submit"
          disabled={refining || feedback.trim().length === 0}
          onClick={submit}
        >
          <Icon name="sparkles" size={14} />
          ให้ AI ปรับ Prompt
        </Button>
      </div>
    </section>
  );
}
