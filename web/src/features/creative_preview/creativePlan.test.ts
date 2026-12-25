import { describe, expect, it } from 'vitest';
import { creativePlanFromJson } from './creativePlan';

describe('creativePlanFromJson', () => {
  it('maps verified facts and scene fields without generated images', () => {
    const plan = creativePlanFromJson({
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
