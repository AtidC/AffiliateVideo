import {
  MAX_PROMPT_CHARS,
  type ParsedHappyWanPrompt,
  type ParsedShot,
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

const THAI_SPEECH_CHARS_PER_SECOND = 11.0;

const SPEAKER_TURN_SPLIT_RE = /(?:\r?\n|\s+\|\s+|\s+\/\s+)/;
const SPEAKER_PREFIX_RE = /^\s*(\[[^\]]{1,40}\]|[^:"“”]{1,40})\s*:\s*(.*)$/;
const SPEAKER_KEYWORDS = [
  'speaker', 'host', 'viewer', 'narrator', 'voice', 'presenter', 'cameraman',
  'friend', 'customer', 'off-screen', 'offscreen',
  'คนดู', 'ผู้ชม', 'ตัวละคร', 'ผู้พูด', 'ผู้บรรยาย', 'ตากล้อง', 'เพื่อน',
  'พิธีกร', 'คนขาย', 'แอดมิน', 'ลูกค้า', 'เสียง', 'หลังกล้อง', 'ในจอ',
];

function looksLikeSpeakerLabel(label: string): boolean {
  const trimmed = label.trim();
  if (!trimmed || trimmed.length > 40) return false;
  if (trimmed.startsWith('[') && trimmed.endsWith(']')) return true;
  const lower = trimmed.toLowerCase();
  return SPEAKER_KEYWORDS.some((kw) => lower.includes(kw));
}

/** Strips speaker-attribution prefixes (e.g. `คนดู (หลังกล้อง):`, `[Viewer]:`) before counting spoken Thai characters. */
export function stripSpeakerLabels(text: string): string {
  return text
    .split(SPEAKER_TURN_SPLIT_RE)
    .map((part) => {
      const trimmed = part.trim();
      if (!trimmed) return '';
      const match = SPEAKER_PREFIX_RE.exec(trimmed);
      if (match && looksLikeSpeakerLabel(match[1])) {
        return match[2].trim();
      }
      return trimmed;
    })
    .filter(Boolean)
    .join(' ');
}

/** Counts base spoken characters, ignoring speaker labels, combining marks (vowels/tone marks), whitespace, and punctuation. */
export function countSpokenChars(text: string): number {
  return stripSpeakerLabels(text).replace(/[\p{Mn}\p{P}\p{S}\s]/gu, '').length;
}

/**
 * Layer 1 instant deterministic lint (0ms, free). Pure function — no network
 * and no LLM. Soft gate: only 'error' issues block the confirm CTA.
 */
export function runPromptLint(input: {
  rawPrompt: string;
  parsed: ParsedHappyWanPrompt;
  shots?: ParsedShot[];
  referenceCount: number;
  durationSeconds: number;
  hasCharacterImage?: boolean;
  videoReferenceCount?: number;
}): LintResult {
  const issues: LintIssue[] = [];
  const {
    rawPrompt,
    parsed,
    referenceCount,
    durationSeconds,
    hasCharacterImage,
    videoReferenceCount,
  } = input;
  const effectiveShots = input.shots ?? parsed.shots;

  if (rawPrompt.length > MAX_PROMPT_CHARS) {
    issues.push({
      rule: 'char_limit',
      severity: 'error',
      message: `Prompt ยาว ${rawPrompt.length.toLocaleString('th-TH')} / ${MAX_PROMPT_CHARS.toLocaleString('th-TH')} ตัวอักษร — เกินขีดจำกัดของ Happy Wan API`,
    });
  }

  const tagSources: string[] = [rawPrompt];
  for (const shot of effectiveShots) {
    if (shot.beats && shot.beats.length > 0) {
      for (const beat of shot.beats) {
        if (beat.text) tagSources.push(beat.text);
      }
    }
  }
  const combinedTagText = tagSources.join('\n');

  const imageTagNumbers = [...combinedTagText.matchAll(/@Image(\d+)/gi)]
    .map((m) => Number(m[1]))
    .filter((n) => Number.isInteger(n) && n > 0);
  const maxTag = imageTagNumbers.length > 0 ? Math.max(...imageTagNumbers) : 0;
  const maxAllowedTag = referenceCount + (hasCharacterImage ? 1 : 0);
  if (maxTag > maxAllowedTag) {
    issues.push({
      rule: 'image_tag_bounds',
      severity: 'warning',
      message: `Prompt อ้างถึง @Image${maxTag} แต่คุณเลือกรูปไว้เพียง ${maxAllowedTag} รูป — ตรวจสอบการจับคู่รูปอ้างอิง`,
    });
  }

  if (videoReferenceCount !== undefined) {
    const videoTagNumbers = [...combinedTagText.matchAll(/@Video(\d+)/gi)]
      .map((m) => Number(m[1]))
      .filter((n) => Number.isInteger(n) && n > 0);
    const maxVideoTag = videoTagNumbers.length > 0 ? Math.max(...videoTagNumbers) : 0;
    if (maxVideoTag > videoReferenceCount) {
      issues.push({
        rule: 'video_tag_bounds',
        severity: 'warning',
        message: `Prompt อ้างถึง @Video${maxVideoTag} แต่คุณแนบวิดีโออ้างอิงไว้เพียง ${videoReferenceCount} คลิป`,
      });
    }
  }

  const shots = [...effectiveShots].sort((a, b) => a.startSec - b.startSec);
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

  for (const shot of effectiveShots) {
    let spokenCount = 0;
    if (shot.beats && shot.beats.length > 0) {
      for (const beat of shot.beats) {
        if ((beat.type ?? '').trim().toLowerCase() === 'line' && beat.text.trim().length > 0) {
          spokenCount += countSpokenChars(beat.text);
        }
      }
    } else if (shot.dialogue) {
      const trimmedDialogue = shot.dialogue.trim();
      if (
        trimmedDialogue.length > 0 &&
        !trimmedDialogue.startsWith('(เงียบ') &&
        trimmedDialogue.toLowerCase() !== 'none'
      ) {
        spokenCount = countSpokenChars(trimmedDialogue);
      }
    }
    if (spokenCount === 0) continue;
    const shotDuration = Number.isFinite(shot.endSec) && Number.isFinite(shot.startSec)
      ? shot.endSec - shot.startSec
      : 0;
    const budget = (shotDuration > 0 ? shotDuration : durationSeconds) * THAI_SPEECH_CHARS_PER_SECOND;
    if (budget > 0 && spokenCount > budget) {
      issues.push({
        rule: 'thai_speech_pacing',
        severity: 'warning',
        message: `Shot ${shot.index}: บทพูดยาว ${spokenCount} ตัวอักษร เกินจังหวะพูดโดยประมาณ (${budget.toFixed(0)} ตัวอักษรสำหรับ ${shotDuration > 0 ? shotDuration : durationSeconds}s) — heuristic`,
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
