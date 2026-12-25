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
