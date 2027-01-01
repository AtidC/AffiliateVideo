import { describe, expect, it } from 'vitest';
import type { GenerationRunView } from './generationRepository';
import {
  computeGenerationProgress,
  computeReceiptSatang,
  computeSubmittingProgress,
  formatDisplayVideoId,
  formatElapsedMMSS,
  getSucceededSceneOutputs,
  isNsfwFailure,
  isRunTerminal,
} from './generationHelpers';

function run(overrides: Partial<GenerationRunView> = {}): GenerationRunView {
  return {
    id: 'run-0001',
    status: 'processing',
    estimateSatang: 11000,
    actualSatang: 10400,
    references: [],
    userNote: '',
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

describe('isNsfwFailure', () => {
  it('detects NSFW and Thai safety rejection messages', () => {
    expect(isNsfwFailure('nsfw: content rejected')).toBe(true);
    expect(isNsfwFailure('NSFW policy violation')).toBe(true);
    expect(isNsfwFailure('เนื้อหาหรือรูปภาพไม่ผ่านเกณฑ์ความปลอดภัย')).toBe(true);
  });

  it('returns false for empty or unrelated failure messages', () => {
    expect(isNsfwFailure(undefined)).toBe(false);
    expect(isNsfwFailure('')).toBe(false);
    expect(isNsfwFailure('gpu timeout')).toBe(false);
    expect(isNsfwFailure('canceled: user canceled')).toBe(false);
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

describe('formatElapsedMMSS', () => {
  it('formats elapsed seconds as zero-padded MM:SS and clamps negatives', () => {
    expect(formatElapsedMMSS(-10)).toBe('00:00');
    expect(formatElapsedMMSS(0)).toBe('00:00');
    expect(formatElapsedMMSS(9)).toBe('00:09');
    expect(formatElapsedMMSS(65)).toBe('01:05');
    expect(formatElapsedMMSS(600.9)).toBe('10:00');
  });
});

describe('computeGenerationProgress', () => {
  it('returns 100% inactive when succeeded', () => {
    expect(computeGenerationProgress(run({ status: 'succeeded' }), 120)).toEqual({
      percent: 100,
      isActive: false,
      stageLabel: 'สร้างวิดีโอเสร็จสมบูรณ์',
    });
  });

  it('returns inactive with succeeded percentage on terminal failures', () => {
    expect(
      computeGenerationProgress(
        run({
          status: 'failed',
          scenes: [
            { sceneId: 'scene-01', status: 'succeeded' },
            { sceneId: 'scene-02', status: 'failed' },
          ],
        }),
        45,
      ),
    ).toEqual({
      percent: 50,
      isActive: false,
      stageLabel: 'สร้างวิดีโอไม่สำเร็จ',
    });
    expect(computeGenerationProgress(run({ status: 'cancelled' }), 20)).toMatchObject({
      percent: 0,
      isActive: false,
      stageLabel: 'ยกเลิกการสร้างวิดีโอแล้ว',
    });
  });

  it('returns 100% inactive when reconciliation_required already has a ready video output', () => {
    expect(
      computeGenerationProgress(
        run({
          status: 'reconciliation_required',
          scenes: [
            {
              sceneId: 'scene-01',
              status: 'succeeded',
              outputUri: 'https://cdn/ready.mp4',
            },
          ],
        }),
        200,
      ),
    ).toEqual({
      percent: 100,
      isActive: false,
      stageLabel: 'สร้างวิดีโอเสร็จแล้ว (ระบบกำลังปรับยอดกระเป๋าเงินเพิ่มเติม)',
    });
    expect(
      computeGenerationProgress(
        run({ status: 'reconciliation_required', scenes: [] }),
        200,
      ),
    ).toMatchObject({
      percent: 0,
      isActive: false,
      stageLabel: 'สร้างวิดีโอไม่สำเร็จ',
    });
  });

  it('starts >= 8% and <= 18% while queued or submitted', () => {
    const start = computeGenerationProgress(run({ status: 'submitted' }), 0);
    const later = computeGenerationProgress(run({ status: 'queued' }), 60);
    expect(start.isActive).toBe(true);
    expect(start.percent).toBeGreaterThanOrEqual(8);
    expect(later.percent).toBeLessThanOrEqual(18);
  });

  it('advances smoothly during single-scene processing up to 94%', () => {
    const base = run({
      status: 'processing',
      scenes: [{ sceneId: 'scene-01', status: 'processing', durationSeconds: 15 }],
    });
    const early = computeGenerationProgress(base, 0);
    const mid = computeGenerationProgress(base, 120);
    const late = computeGenerationProgress(base, 900);
    expect(early.isActive).toBe(true);
    expect(early.percent).toBeGreaterThanOrEqual(18);
    expect(mid.percent).toBeGreaterThan(early.percent);
    expect(late.percent).toBeLessThanOrEqual(94);
    expect(late.percent).toBeGreaterThanOrEqual(mid.percent);
  });

  it('combines succeeded scenes with partial in-progress credit for multi-scene runs', () => {
    const multi = run({
      status: 'processing',
      scenes: [
        { sceneId: 'scene-01', status: 'succeeded' },
        { sceneId: 'scene-02', status: 'processing' },
      ],
    });
    const p = computeGenerationProgress(multi, 90);
    expect(p.isActive).toBe(true);
    expect(p.percent).toBeGreaterThan(50);
    expect(p.percent).toBeLessThanOrEqual(95);
  });
});

describe('computeSubmittingProgress', () => {
  it('starts at 5% and clamps at 15% while submitting', () => {
    const p0 = computeSubmittingProgress(0);
    const p10 = computeSubmittingProgress(10);
    const p60 = computeSubmittingProgress(60);
    expect(p0.isActive).toBe(true);
    expect(p0.percent).toBe(5);
    expect(p10.isActive).toBe(true);
    expect(p10.percent).toBeGreaterThanOrEqual(5);
    expect(p10.percent).toBeLessThanOrEqual(15);
    expect(p60.isActive).toBe(true);
    expect(p60.percent).toBe(15);
    expect(p0.stageLabel).toContain('กำลังเตรียม');
  });
});

describe('formatDisplayVideoId', () => {
  it('strips leading run- and trailing sequence number', () => {
    expect(formatDisplayVideoId('run-1798716995930486000-0001')).toBe('1798716995930486000');
    expect(formatDisplayVideoId('run-12345')).toBe('12345');
    expect(formatDisplayVideoId('')).toBe('');
  });
});
