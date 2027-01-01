import type { GenerationRunView } from './generationRepository';

const TERMINAL_RUN_STATUSES = new Set([
  'succeeded',
  'failed',
  'cancelled',
  'reconciliation_required',
]);

/** True when the run reached a terminal state and polling can stop. */
export function isRunTerminal(status: string): boolean {
  return TERMINAL_RUN_STATUSES.has(status);
}

/** True when a provider failure message indicates an NSFW/safety rejection. */
export function isNsfwFailure(message?: string): boolean {
  if (!message) return false;
  return /\bnsfw\b/i.test(message) || message.includes('ไม่ผ่านเกณฑ์ความปลอดภัย');
}

export interface ReceiptSatang {
  runId: string;
  estimateSatang: number;
  actualSatang: number;
  refundedSatang: number;
}

/**
 * Computes the real usage receipt from integer satang returned by the
 * backend. Refunded = released reservation (never negative).
 */
export function computeReceiptSatang(run: GenerationRunView): ReceiptSatang {
  const estimateSatang = Math.max(0, Math.round(run.estimateSatang));
  const actualSatang = Math.max(0, Math.round(run.actualSatang));
  return {
    runId: run.id,
    estimateSatang,
    actualSatang,
    refundedSatang: Math.max(0, estimateSatang - actualSatang),
  };
}

/** Output URIs of succeeded scenes, in scene order. */
export function getSucceededSceneOutputs(run: GenerationRunView): string[] {
  return run.scenes
    .filter((scene) => scene.status === 'succeeded' && scene.outputUri)
    .map((scene) => scene.outputUri as string);
}

export interface GenerationProgressState {
  percent: number;
  isActive: boolean;
  stageLabel: string;
}

/**
 * Initial progress state shown immediately while POST /generation-runs
 * (including Stage 2 prompt compile) is still in flight.
 */
export function computeSubmittingProgress(elapsedSec: number): GenerationProgressState {
  return {
    percent: Math.min(15, Math.max(5, Math.round(5 + Math.max(0, elapsedSec) * 0.4))),
    isActive: true,
    stageLabel: 'กำลังเตรียมคำสั่งและส่งงานสร้างวิดีโอ...',
  };
}

/** Formats a run ID for display by stripping leading "run-" and trailing "-NNNN". */
export function formatDisplayVideoId(runId: string): string {
  return runId.trim().replace(/^run-/i, '').replace(/-\d+$/, '');
}

/** Formats elapsed seconds as zero-padded MM:SS (clamping negatives to 0). */
export function formatElapsedMMSS(seconds: number): string {
  const safe = Math.max(0, Math.floor(seconds));
  const mins = Math.floor(safe / 60);
  const secs = safe % 60;
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
}

/**
 * Estimates user-facing generation progress for async video providers that
 * only report coarse statuses (queued / processing / succeeded / failed).
 */
export function computeGenerationProgress(
  run: GenerationRunView,
  elapsedSec: number,
): GenerationProgressState {
  const total = run.scenes.length;
  const succeeded = run.scenes.filter((s) => s.status === 'succeeded').length;

  if (run.status === 'succeeded') {
    return {
      percent: 100,
      isActive: false,
      stageLabel: 'สร้างวิดีโอเสร็จสมบูรณ์',
    };
  }
  if (
    run.status === 'reconciliation_required' &&
    getSucceededSceneOutputs(run).length > 0
  ) {
    return {
      percent: 100,
      isActive: false,
      stageLabel: 'สร้างวิดีโอเสร็จแล้ว (ระบบกำลังปรับยอดกระเป๋าเงินเพิ่มเติม)',
    };
  }
  if (
    run.status === 'failed' ||
    run.status === 'cancelled' ||
    run.status === 'reconciliation_required'
  ) {
    return {
      percent: total > 0 ? Math.round((succeeded / total) * 100) : 0,
      isActive: false,
      stageLabel:
        run.status === 'cancelled'
          ? 'ยกเลิกการสร้างวิดีโอแล้ว'
          : 'สร้างวิดีโอไม่สำเร็จ',
    };
  }

  const safeElapsed = Math.max(0, elapsedSec);

  if (total > 1) {
    const base = (succeeded / total) * 100;
    const partial = (1 / total) * 100 * (1 - Math.exp(-safeElapsed / 90)) * 0.85;
    const percent = Math.min(95, Math.max(8, Math.round(base + partial)));
    const stageLabel =
      percent < 40
        ? 'AI กำลังจัดเตรียมเฟรมและตัวละครอ้างอิง...'
        : percent < 75
          ? 'AI กำลังเรนเดอร์ภาพเคลื่อนไหวและเสียงภาษาไทย...'
          : 'กำลังเก็บรายละเอียดและประมวลผลขั้นสุดท้าย...';
    return { percent, isActive: true, stageLabel };
  }

  if (run.status === 'queued' || run.status === 'submitted') {
    return {
      percent: Math.min(18, Math.round(8 + safeElapsed * 0.4)),
      isActive: true,
      stageLabel: 'ส่งงานแล้ว · กำลังรอคิวจากผู้ให้บริการวิดีโอ',
    };
  }

  const videoDuration = Math.max(
    5,
    run.scenes.reduce((sum, s) => sum + (s.durationSeconds ?? 0), 0) || 15,
  );
  const expectedSec = Math.max(90, videoDuration * 12);
  const percent = Math.min(
    94,
    Math.max(18, Math.round(18 + 76 * (1 - Math.exp(-safeElapsed / expectedSec)))),
  );
  const stageLabel =
    percent < 40
      ? 'AI กำลังจัดเตรียมเฟรมและตัวละครอ้างอิง...'
      : percent < 75
        ? 'AI กำลังเรนเดอร์ภาพเคลื่อนไหวและเสียงภาษาไทย...'
        : 'กำลังเก็บรายละเอียดและประมวลผลขั้นสุดท้าย...';
  return { percent, isActive: true, stageLabel };
}
