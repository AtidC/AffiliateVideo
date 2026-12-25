import { describe, expect, it } from 'vitest';
import type { GenerationRunView } from './generationRepository';
import {
  computeReceiptSatang,
  getSucceededSceneOutputs,
  isRunTerminal,
} from './generationHelpers';

function run(overrides: Partial<GenerationRunView> = {}): GenerationRunView {
  return {
    id: 'run-0001',
    status: 'processing',
    estimateSatang: 11000,
    actualSatang: 10400,
    scenes: [],
    ...overrides,
  };
}

describe('isRunTerminal', () => {
  it('marks succeeded, failed, cancelled and reconciliation_required as terminal', () => {
    expect(isRunTerminal('succeeded')).toBe(true);
    expect(isRunTerminal('failed')).toBe(true);
    expect(isRunTerminal('cancelled')).toBe(true);
    expect(isRunTerminal('reconciliation_required')).toBe(true);
  });

  it('keeps queued, submitted and processing non-terminal', () => {
    expect(isRunTerminal('queued')).toBe(false);
    expect(isRunTerminal('submitted')).toBe(false);
    expect(isRunTerminal('processing')).toBe(false);
  });
});

describe('computeReceiptSatang', () => {
  it('computes a partial refund from integer satang', () => {
    const receipt = computeReceiptSatang(run());
    expect(receipt.runId).toBe('run-0001');
    expect(receipt.estimateSatang).toBe(11000);
    expect(receipt.actualSatang).toBe(10400);
    expect(receipt.refundedSatang).toBe(600);
  });

  it('returns zero refund when actual equals estimate', () => {
    const receipt = computeReceiptSatang(
      run({ estimateSatang: 10500, actualSatang: 10500 }),
    );
    expect(receipt.refundedSatang).toBe(0);
  });

  it('never returns a negative refund', () => {
    const receipt = computeReceiptSatang(
      run({ estimateSatang: 5000, actualSatang: 7000 }),
    );
    expect(receipt.refundedSatang).toBe(0);
  });

  it('keeps integer satang math exact', () => {
    const receipt = computeReceiptSatang(
      run({ estimateSatang: 12345, actualSatang: 1 }),
    );
    expect(receipt.estimateSatang).toBe(12345);
    expect(receipt.actualSatang).toBe(1);
    expect(receipt.refundedSatang).toBe(12344);
  });
});

describe('getSucceededSceneOutputs', () => {
  it('returns only succeeded scene output URIs in order', () => {
    const result = getSucceededSceneOutputs(
      run({
        scenes: [
          { sceneId: 'scene-01', status: 'succeeded', outputUri: 'https://cdn/1.mp4' },
          { sceneId: 'scene-02', status: 'failed', outputUri: 'https://cdn/2.mp4' },
          { sceneId: 'scene-03', status: 'succeeded', outputUri: 'https://cdn/3.mp4' },
          { sceneId: 'scene-04', status: 'succeeded' },
        ],
      }),
    );
    expect(result).toEqual(['https://cdn/1.mp4', 'https://cdn/3.mp4']);
  });

  it('returns an empty array when nothing succeeded', () => {
    expect(getSucceededSceneOutputs(run())).toEqual([]);
  });
});
