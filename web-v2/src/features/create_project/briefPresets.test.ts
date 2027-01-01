import { describe, expect, it } from 'vitest';
import { BRIEF_PRESETS, getPresetCastDefaults } from './briefPresets';

describe('BRIEF_PRESETS (7 flat affiliate presets)', () => {
  it('defines exactly 7 flat presets with no goal split', () => {
    expect(BRIEF_PRESETS).toHaveLength(7);
    for (const preset of BRIEF_PRESETS) {
      expect('goal' in preset).toBe(false);
    }
  });

  it('matches active IDs, archetypes, defaultVoiceMode, recommendedSeconds (15s), and tier', () => {
    const summary = BRIEF_PRESETS.map((p) => ({
      id: p.id,
      archetype: p.archetype,
      defaultVoiceMode: p.defaultVoiceMode,
      recommendedSeconds: p.recommendedSeconds,
      tier: p.tier,
    }));

    expect(summary).toEqual([
      { id: 'product-demo', archetype: 'visual_proof', defaultVoiceMode: 'character', recommendedSeconds: 15, tier: 1 },
      { id: 'before-after', archetype: 'visual_proof', defaultVoiceMode: 'character', recommendedSeconds: 15, tier: 1 },
      { id: 'pov-review', archetype: 'presenter', defaultVoiceMode: 'offscreen_person', recommendedSeconds: 15, tier: 2 },
      { id: 'tryon-fit', archetype: 'visual_proof', defaultVoiceMode: 'character', recommendedSeconds: 15, tier: 1 },
      { id: 'problem-compare', archetype: 'presenter', defaultVoiceMode: 'character', recommendedSeconds: 15, tier: 2 },
      { id: 'unboxing-asmr', archetype: 'visual_asmr', defaultVoiceMode: 'none', recommendedSeconds: 15, tier: 1 },
      { id: 'allure-dance', archetype: 'visual_rhythm', defaultVoiceMode: 'none', recommendedSeconds: 15, tier: 1 },
    ]);
  });

  it('removes briefText auto-fill and supportsSeries from every preset', () => {
    for (const preset of BRIEF_PRESETS) {
      expect('briefText' in preset).toBe(false);
      expect('supportsSeries' in preset).toBe(false);
    }
  });

  it('returns offscreen cast and no-BGM defaults for pov-review', () => {
    expect(getPresetCastDefaults('pov-review')).toEqual({
      cast: [{ name: 'คนหลังกล้อง', visualSource: 'offscreen' }],
      noSpeech: false,
      narratorEnabled: false,
      bgmMode: 'none',
    });
  });
});
