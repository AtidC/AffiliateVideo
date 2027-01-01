import { describe, expect, it } from 'vitest';
import { parseVideoPromptPlan, emptyVideoPromptPlan } from './videoPromptPlan';
import { resolveThinkingProductTitle } from './PromptStudioContext';

describe('parseVideoPromptPlan', () => {
  it('maps verified facts and scene fields without generated images', () => {
    const plan = parseVideoPromptPlan({
      projectId: 'project-1',
      revision: 2,
      status: 'draft',
      productTitle: 'สินค้า',
      product: {
        facts: ['verified fact'],
        unknowns: ['unknown claim'],
      },
      audience: 'audience',
      concept: 'concept',
      character: 'character',
      visualDirection: 'visual',
      hook: 'hook',
      script: 'script',
      audio: 'audio',
      cta: 'cta',
      rationale: 'rationale',
      scenes: [
        {
          sceneId: 'scene-01',
          purpose: 'HOOK',
          durationSeconds: 5,
          visualAction: 'action',
          camera: 'camera',
          voiceover: 'voice',
          onScreenText: 'text',
          r2vPrompt: 'prompt',
        },
      ],
    });

    expect(plan.facts).toEqual(['verified fact']);
    expect(plan.unknowns).toEqual(['unknown claim']);
    expect(plan.scenes[0]).toMatchObject({
      id: 'scene-01',
      durationSeconds: 5,
      r2vPrompt: 'prompt',
    });
  });
});

describe('resolveThinkingProductTitle', () => {
  it('returns an empty string for empty or whitespace-only input', () => {
    expect(resolveThinkingProductTitle('')).toBe('');
    expect(resolveThinkingProductTitle('   ')).toBe('');
    expect(resolveThinkingProductTitle('\t\n')).toBe('');
  });

  it('trims and returns the real product title', () => {
    expect(resolveThinkingProductTitle('  เซรั่มวิตามินซีจาก Shopee  ')).toBe(
      'เซรั่มวิตามินซีจาก Shopee',
    );
  });

  it('never falls back to the mock plan title', () => {
    const result = resolveThinkingProductTitle('');
    expect(result).toBe(emptyVideoPromptPlan.productTitle);
    expect(result).toBe('');
  });
});

describe('parseVideoPromptPlan v2.0', () => {
  it('parses HappyWan-native v2.0 fields', () => {
    const plan = parseVideoPromptPlan({
      schemaVersion: '2.0',
      projectId: 'p1',
      revision: 1,
      status: 'draft',
      productTitle: 'สินค้า',
      overview: 'โมเมนต์เช้าที่ดูแลตัวเอง',
      visualDirection: 'warm bedroom light',
      character: 'young Thai woman',
      referenceMappings: [
        { code: '@Image1', role: 'Product reference', retain: 'bottle shape', ignore: 'badges' },
      ],
      objectInventory: ['1x serum bottle (@Image1): starts on desk'],
      shots: [
        {
          index: 1,
          startSec: 0,
          endSec: 5,
          tag: 'HOOK',
          action: 'open curtain',
          camera: 'medium close-up',
          dialogue: 'เช้านี้ผิวสดใส',
          audio: 'soft ambience',
        },
      ],
      targetDurationSeconds: 15,
      referenceCount: 1,
    });

    expect(plan.overview).toBe('โมเมนต์เช้าที่ดูแลตัวเอง');
    expect(plan.referenceMappings).toEqual([
      { code: '@Image1', role: 'Product reference', retain: 'bottle shape', ignore: 'badges' },
    ]);
    expect(plan.objectInventory).toEqual(['1x serum bottle (@Image1): starts on desk']);
    expect(plan.shots).toHaveLength(1);
    expect(plan.shots[0]).toMatchObject({ index: 1, startSec: 0, endSec: 5, tag: 'HOOK' });
    expect(plan.targetDurationSeconds).toBe(15);
    expect(plan.referenceCount).toBe(1);
  });

  it('parses legacy v1.4 JSON safely with empty v2.0 fields', () => {
    const plan = parseVideoPromptPlan({
      schemaVersion: '1.4',
      projectId: 'p1',
      revision: 1,
      status: 'draft',
      productTitle: 'สินค้า',
      concept: 'legacy concept',
      character: 'ch',
      visualDirection: 'v',
      scenes: [],
    });
    expect(plan.overview).toBe('legacy concept');
    expect(plan.referenceMappings).toEqual([]);
    expect(plan.shots).toEqual([]);
    expect(plan.targetDurationSeconds).toBe(0);
  });

  it('clamps out-of-range targetDurationSeconds to 0', () => {
    const plan = parseVideoPromptPlan({ targetDurationSeconds: 120 });
    expect(plan.targetDurationSeconds).toBe(0);
  });

  it('parses stage for 2-stage pipeline', () => {
    expect(parseVideoPromptPlan({ stage: 'storyboard' }).stage).toBe('storyboard');
    expect(parseVideoPromptPlan({ stage: 'compiled' }).stage).toBe('compiled');
    expect(parseVideoPromptPlan({ stage: 'unknown' }).stage).toBe('');
    expect(parseVideoPromptPlan({}).stage).toBe('');
  });
});
