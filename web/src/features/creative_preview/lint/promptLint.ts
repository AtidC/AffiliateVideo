import {
  MAX_PRODUCT_IMAGES,
  MAX_PROMPT_CHARS,
  type ParsedHappyWanPrompt,
} from '../parser/happyWanPromptParser';

export type LintSeverity = 'error' | 'warning' | 'info';

export interface LintIssue {
  rule: string;
  severity: LintSeverity;
  message: string;
}

export interface LintResult {
  issues: LintIssue[];
}

const THAI_SPEECH_CHARS_PER_SECOND = 5.0;

/**
 * Layer 1 instant deterministic lint (0ms, free). Pure function — no network
 * and no LLM. Soft gate: only 'error' issues block the confirm CTA.
 */
export function runPromptLint(input: {
  rawPrompt: string;
  parsed: ParsedHappyWanPrompt;
  referenceCount: number;
  durationSeconds: number;
}): LintResult {
  const issues: LintIssue[] = [];
  const { rawPrompt, parsed, referenceCount, durationSeconds } = input;

  if (rawPrompt.length > MAX_PROMPT_CHARS) {
    issues.push({
      rule: 'char_limit',
      severity: 'error',
      message: `Prompt ยาว ${rawPrompt.length.toLocaleString('th-TH')} / ${MAX_PROMPT_CHARS.toLocaleString('th-TH')} ตัวอักษร — เกินขีดจำกัดของ Happy Wan API`,
    });
  }

  if (referenceCount < 1 || referenceCount > MAX_PRODUCT_IMAGES) {
    issues.push({
      rule: 'reference_quota',
      severity: 'error',
      message: `ต้องเลือกรูปสินค้าอ้างอิง 1–${MAX_PRODUCT_IMAGES} รูป (ปัจจุบัน ${referenceCount} รูป)`,
    });
  }

  const imageTagNumbers = [...rawPrompt.matchAll(/@Image(\d+)/gi)]
    .map((m) => Number(m[1]))
    .filter((n) => Number.isInteger(n) && n > 0);
  const maxTag = imageTagNumbers.length > 0 ? Math.max(...imageTagNumbers) : 0;
  if (maxTag > referenceCount) {
    issues.push({
      rule: 'image_tag_bounds',
      severity: 'warning',
      message: `Prompt อ้างถึง @Image${maxTag} แต่คุณเลือกรูปไว้เพียง ${referenceCount} รูป — ตรวจสอบการจับคู่รูปอ้างอิง`,
    });
  }

  const shots = [...parsed.shots].sort((a, b) => a.startSec - b.startSec);
  let prevEnd = 0;
  for (const shot of shots) {
    if (!Number.isFinite(shot.startSec) || !Number.isFinite(shot.endSec)) continue;
    if (shot.startSec > prevEnd + 0.001) {
      issues.push({
        rule: 'timestamp_continuity',
        severity: 'warning',
        message: `Shot ${shot.index} เริ่มที่ ${shot.startSec}s แต่ช็อตก่อนหน้าจบที่ ${prevEnd}s — ไทม์ไลน์มีช่วงว่าง`,
      });
    }
    prevEnd = Math.max(prevEnd, shot.endSec);
  }
  if (shots.length > 0 && Number.isFinite(prevEnd) && durationSeconds > 0 && prevEnd > durationSeconds + 0.001) {
    issues.push({
      rule: 'timestamp_continuity',
      severity: 'warning',
      message: `ไทม์ไลน์รวม ${prevEnd}s เกินความยาวที่ตั้งไว้ ${durationSeconds}s`,
    });
  }

  for (const shot of parsed.shots) {
    if (!shot.dialogue) continue;
    const shotDuration = Number.isFinite(shot.endSec) && Number.isFinite(shot.startSec)
      ? shot.endSec - shot.startSec
      : 0;
    const budget = (shotDuration > 0 ? shotDuration : durationSeconds) * THAI_SPEECH_CHARS_PER_SECOND;
    if (budget > 0 && shot.dialogue.length > budget) {
      issues.push({
        rule: 'thai_speech_pacing',
        severity: 'warning',
        message: `Shot ${shot.index}: บทพูดยาว ${shot.dialogue.length} ตัวอักษร เกินจังหวะพูดโดยประมาณ (${budget.toFixed(0)} ตัวอักษรสำหรับ ${shotDuration > 0 ? shotDuration : durationSeconds}s) — heuristic`,
      });
    }
  }

  if (parsed.negativePrompt.trim().length === 0) {
    issues.push({
      rule: 'system_negative_present',
      severity: 'info',
      message: 'ยังไม่พบส่วน Negative Prompt — ระบบจะเติมกฎป้องกันพื้นฐานให้อัตโนมัติก่อนส่งเข้า Happy Wan',
    });
  }

  return { issues };
}

/** Soft gate: true only when an 'error' issue exists. */
export function hasBlockingLintError(result: LintResult): boolean {
  return result.issues.some((issue) => issue.severity === 'error');
}
