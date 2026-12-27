import { useState } from 'react';
import { Badge, Button, Icon } from '../../../shared/ui';
import type { PromptQAReportView } from '../promptRepository';

const QUICK_CHIPS = [
  'ปรับบทพูดให้เป็นธรรมชาติขึ้น',
  'ลดการใช้มือจับสินค้า',
  'กระชับช็อตให้ไม่แน่นเกินไป',
  'เน้นโทนเล่าเรื่องจริงใจ',
];

const QA_CATEGORY_LABELS: Record<string, string> = {
  object_count: 'จำนวนวัตถุ',
  continuity: 'ความต่อเนื่อง',
  physics: 'ฟิสิกส์',
  other: 'อื่น ๆ',
};

const QA_SEVERITY_TONES: Record<string, 'success' | 'warning' | 'danger' | 'neutral'> = {
  pass: 'success',
  warning: 'warning',
  error: 'danger',
};

interface AiRefineBarProps {
  refining: boolean;
  elapsedMs: number;
  onSubmit: (feedback: string) => void;
  onCancel: () => void;
  projectId?: string;
  qaReport?: PromptQAReportView | null;
  qaError?: string | null;
  qaChecking?: boolean;
  onRunQACheck?: () => void;
  onAutoFix?: (issueMessage: string) => void;
  onAutoFixAll?: (summaryFeedback: string) => void;
}

export function AiRefineBar({
  refining,
  elapsedMs,
  onSubmit,
  onCancel,
  projectId,
  qaReport = null,
  qaError = null,
  qaChecking = false,
  onRunQACheck,
  onAutoFix,
  onAutoFixAll,
}: AiRefineBarProps) {
  const [feedback, setFeedback] = useState('');

  function submit() {
    const value = feedback.trim();
    if (value.length === 0) return;
    onSubmit(value);
    setFeedback('');
  }

  const seconds = Math.floor(elapsedMs / 1000);
  const timer = `${String(Math.floor(seconds / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`;

  const qaIssues = qaReport && Array.isArray(qaReport.issues) ? qaReport.issues : [];
  const actionableQaIssues = qaIssues
    .filter((i) => i.severity !== 'pass')
    .map(
      (i) =>
        `${i.shot ? `${i.shot}: ` : ''}${i.message}${i.suggestion ? ` (แนะนำ: ${i.suggestion})` : ''}`,
    );
  const canAutoFixAll = actionableQaIssues.length >= 2;
  const qaTone =
    qaReport?.status === 'error'
      ? 'danger'
      : qaReport?.status === 'warning'
        ? 'warning'
        : 'success';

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
              พิมพ์คำสั่งปรับ Prompt หรือกดตรวจ Physics &amp; Continuity ให้ AI ช่วยเช็กก่อนสร้างวิดีโอ
            </p>
          </div>
        </div>
        {onRunQACheck && (
          <Button
            variant="outline"
            size="sm"
            loading={qaChecking}
            onClick={onRunQACheck}
            disabled={!projectId || refining}
          >
            <Icon name="sparkles" size={14} />
            ตรวจ Physics &amp; Continuity (AI)
          </Button>
        )}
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

      {(qaReport || qaError) && (
        <div className="studio-refine__qa" aria-label="ผลตรวจ Physics & Continuity">
          {qaReport && (
            <div className="studio-qa__report">
              <div className="studio-refine__qa-head">
                <div className="studio-refine__qa-status">
                  <Badge tone={qaTone}>
                    {qaReport.status === 'pass'
                      ? 'ผ่าน'
                      : qaReport.status === 'error'
                        ? `ควรแก้ ${actionableQaIssues.length} จุด`
                        : `แนะนำปรับ ${actionableQaIssues.length} จุด`}
                  </Badge>
                  {qaReport.cached && (
                    <span className="muted small">(ผลแคช)</span>
                  )}
                </div>
                {canAutoFixAll && onAutoFixAll && (
                  <Button
                    variant="primary"
                    size="sm"
                    disabled={refining}
                    onClick={() =>
                      onAutoFixAll(
                        actionableQaIssues.map((issue, i) => `${i + 1}. ${issue}`).join('\n'),
                      )
                    }
                  >
                    <Icon name="sparkles" size={14} />
                    ให้ AI แก้ทุกจุดในรอบเดียว
                  </Button>
                )}
              </div>

              {qaReport.summary && (
                <p className="studio-qa__report-summary">{qaReport.summary}</p>
              )}

              {qaIssues.length > 0 && (
                <ul className="studio-qa__list">
                  {qaIssues.map((issue, index) => (
                    <li
                      key={`qa-${index}`}
                      className={`studio-qa__item studio-qa__item--${issue.severity === 'error' ? 'danger' : issue.severity === 'warning' ? 'warning' : 'info'}`}
                    >
                      <div className="studio-qa__item-body">
                        <Badge tone={QA_SEVERITY_TONES[issue.severity] ?? 'neutral'}>
                          {QA_CATEGORY_LABELS[issue.category] ?? issue.category}
                        </Badge>
                        <span className="studio-qa__item-text">
                          {issue.shot && <strong>{issue.shot}: </strong>}
                          {issue.message}
                          {issue.suggestion && (
                            <span className="studio-qa__suggestion">
                              {' '}— แนะนำ: {issue.suggestion}
                            </span>
                          )}
                        </span>
                      </div>
                      {issue.severity !== 'pass' && onAutoFix && (
                        <Button
                          variant="primary"
                          size="sm"
                          disabled={refining}
                          onClick={() =>
                            onAutoFix(
                              `${issue.shot ? `${issue.shot}: ` : ''}${issue.message}${issue.suggestion ? ` (แนะนำ: ${issue.suggestion})` : ''}`,
                            )
                          }
                        >
                          <Icon name="sparkles" size={14} />
                          ให้ AI แก้จุดนี้ให้
                        </Button>
                      )}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}

          {qaError && (
            <p className="studio-qa__error" role="status">
              {qaError}
            </p>
          )}
        </div>
      )}
    </section>
  );
}
