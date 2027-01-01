import { describe, expect, it } from 'vitest';
import {
  buildDeterministicReferences,
  deriveVoiceModeFromCast,
  emptyVideoPromptPlan,
  normalizeShotBeats,
  parseVideoPromptPlan,
} from './videoPromptPlan';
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

  it('parses v2.2 screenplay fields, 6 archetypes, and 4 voice modes', () => {
    const plan = parseVideoPromptPlan({
      schemaVersion: '2.0',
      presetId: 'before-after',
      archetype: 'visual_proof',
      voiceMode: 'offscreen_person',
      performanceDirection: 'Natural and playful',
      soundPolicy: 'No background music',
      cameraGrammar: 'Single room, keep axis',
      ending: 'Smile hold',
      characters: [
        { name: 'Mai', role: 'Host', onScreen: true, appearance: '24yo woman', voice: 'bright', audioRef: '@Audio2' },
      ],
      shots: [
        {
          index: 1,
          startSec: 0,
          endSec: 5,
          action: 'Holds shirt',
          camera: 'Medium shot',
          beats: [
            { type: 'action', text: 'Lifts shirt' },
            { type: 'line', speaker: 'Mai', delivery: 'smiling', mode: 'synced', text: 'นุ่มมากแก' },
          ],
        },
      ],
    });
    expect(plan.voiceMode).toBe('offscreen_person');
    expect(plan.presetId).toBe('before-after');
    expect(plan.archetype).toBe('visual_proof');
    expect(plan.characters[0]).toMatchObject({ name: 'Mai', onScreen: true, audioRef: '@Audio2' });
    expect(plan.shots[0].beats).toHaveLength(2);
    expect(plan.soundPolicy).toBe('No background music');
    expect(parseVideoPromptPlan({ voiceMode: 'none' }).voiceMode).toBe('none');
    expect(parseVideoPromptPlan({ voiceMode: 'narrator' }).voiceMode).toBe('narrator');
    expect(parseVideoPromptPlan({ presetId: 'allure-dance', archetype: 'visual_rhythm' }).archetype).toBe('visual_rhythm');
  });
});

describe('v2.4 cast[] & clipAudio helpers', () => {
  it('parses cast (without requiring speakingRole) and clipAudio.noSpeech defensively', () => {
    const plan = parseVideoPromptPlan({
      schemaVersion: '2.0',
      cast: [
        {
          id: 'c1',
          name: 'น้องเมย์',
          visualSource: 'saved',
          characterId: 'char-1',
          imageUrl: 'https://cdn.example.com/may.jpg',
          voiceSource: 'voice_reference',
          audioUrl: 'https://cdn.example.com/may.wav',
        },
        {
          name: 'คนหลังกล้อง',
          visualSource: 'offscreen',
          speakingRole: 'offscreen',
          voiceSource: 'vocal_track',
          audioUrl: 'https://cdn.example.com/behind.wav',
        },
      ],
      clipAudio: {
        noSpeech: true,
        narrator: { enabled: true, source: 'ai', voiceTraits: 'ชายวัย 30 ทุ้มนุ่ม' },
        bgm: { mode: 'bgm_reference', prompt: '  lo-fi ชิล ๆ  ', audioUrl: 'https://cdn.example.com/bgm.wav' },
      },
    });
    expect(plan.cast).toHaveLength(2);
    expect(plan.cast[0].speakingRole).toBeUndefined();
    expect(plan.cast[0]).toMatchObject({ voiceSource: 'voice_reference' });
    expect(plan.cast[1]).toMatchObject({ speakingRole: 'offscreen', voiceSource: 'vocal_track' });
    expect(plan.clipAudio).toEqual({
      noSpeech: true,
      narrator: { enabled: true, source: 'ai', voiceTraits: 'ชายวัย 30 ทุ้มนุ่ม' },
      bgm: { mode: 'bgm_reference', prompt: 'lo-fi ชิล ๆ', audioUrl: 'https://cdn.example.com/bgm.wav' },
    });
  });

  it('derives voiceMode cleanly from visualSource and clipAudio.noSpeech', () => {
    expect(deriveVoiceModeFromCast(
      [{ name: 'A', visualSource: 'ai', voiceSource: 'ai' }],
      { noSpeech: true, narrator: { enabled: true, source: 'ai' }, bgm: { mode: 'ai' } },
    )).toBe('none');
    expect(deriveVoiceModeFromCast(
      [],
      { noSpeech: false, narrator: { enabled: true, source: 'ai' }, bgm: { mode: 'ai' } },
    )).toBe('narrator');
    expect(deriveVoiceModeFromCast(
      [],
      { noSpeech: false, narrator: { enabled: false, source: 'ai' }, bgm: { mode: 'none' } },
    )).toBe('offscreen_person');
    expect(deriveVoiceModeFromCast(
      [{ name: 'Behind', visualSource: 'offscreen', voiceSource: 'ai' }],
      null,
    )).toBe('offscreen_person');
    expect(deriveVoiceModeFromCast(
      [{ name: 'May', visualSource: 'ai', speakingRole: 'silent', voiceSource: 'ai' }],
      null,
    )).toBe('character');
  });

  it('builds deterministic references: product -> cast images -> cast audios -> narrator -> bgm -> video', () => {
    const refs = buildDeterministicReferences({
      productImages: ['https://cdn.example.com/p1.jpg', 'https://cdn.example.com/p2.jpg'],
      cast: [
        {
          name: 'May',
          visualSource: 'saved',
          imageUrl: 'https://cdn.example.com/may.jpg',
          voiceSource: 'voice_reference',
          audioUrl: 'https://cdn.example.com/may.wav',
        },
        {
          name: 'Behind',
          visualSource: 'offscreen',
          imageUrl: 'https://cdn.example.com/should-skip.jpg',
          voiceSource: 'vocal_track',
          audioUrl: 'https://cdn.example.com/behind.wav',
        },
      ],
      clipAudio: {
        noSpeech: false,
        narrator: { enabled: true, source: 'voice_reference', audioUrl: 'https://cdn.example.com/narr.wav' },
        bgm: { mode: 'bgm_reference', audioUrl: 'https://cdn.example.com/bgm.wav' },
      },
      videoReferences: [{ url: 'https://cdn.example.com/ref.mp4', startSec: 0, endSec: 5, purpose: 'demo_action' }],
    });
    expect(refs).toEqual([
      { type: 'product_image', url: 'https://cdn.example.com/p1.jpg' },
      { type: 'product_image', url: 'https://cdn.example.com/p2.jpg' },
      { type: 'character_image', url: 'https://cdn.example.com/may.jpg' },
      { type: 'voice_audio', url: 'https://cdn.example.com/may.wav' },
      { type: 'voice_audio', url: 'https://cdn.example.com/behind.wav' },
      { type: 'voice_audio', url: 'https://cdn.example.com/narr.wav' },
      { type: 'bgm_audio', url: 'https://cdn.example.com/bgm.wav' },
      { type: 'reference_video', url: 'https://cdn.example.com/ref.mp4' },
    ]);
  });

  it('omits cast & narrator speech audio refs when clipAudio.noSpeech=true while keeping bgm_audio', () => {
    const refs = buildDeterministicReferences({
      productImages: ['https://cdn.example.com/p1.jpg'],
      cast: [
        {
          name: 'May',
          visualSource: 'saved',
          imageUrl: 'https://cdn.example.com/may.jpg',
          voiceSource: 'voice_reference',
          audioUrl: 'https://cdn.example.com/may.wav',
        },
      ],
      clipAudio: {
        noSpeech: true,
        narrator: { enabled: true, source: 'voice_reference', audioUrl: 'https://cdn.example.com/narr.wav' },
        bgm: { mode: 'bgm_reference', audioUrl: 'https://cdn.example.com/bgm.wav' },
      },
      videoReferences: [{ url: 'https://cdn.example.com/ref.mp4', startSec: 0, endSec: 5, purpose: 'demo_action' }],
    });
    expect(refs).toEqual([
      { type: 'product_image', url: 'https://cdn.example.com/p1.jpg' },
      { type: 'character_image', url: 'https://cdn.example.com/may.jpg' },
      { type: 'bgm_audio', url: 'https://cdn.example.com/bgm.wav' },
      { type: 'reference_video', url: 'https://cdn.example.com/ref.mp4' },
    ]);
  });

  it('falls back to legacy flat references when cast and clipAudio are absent', () => {
    const refs = buildDeterministicReferences({
      productImages: ['https://cdn.example.com/p1.jpg'],
      characterImageUrl: 'https://cdn.example.com/char.jpg',
      voiceAudioUrl: 'https://cdn.example.com/v1.wav',
      secondaryVoiceAudioUrl: 'https://cdn.example.com/v2.wav',
    });
    expect(refs).toEqual([
      { type: 'product_image', url: 'https://cdn.example.com/p1.jpg' },
      { type: 'character_image', url: 'https://cdn.example.com/char.jpg' },
      { type: 'voice_audio', url: 'https://cdn.example.com/v1.wav' },
      { type: 'voice_audio', url: 'https://cdn.example.com/v2.wav' },
    ]);
  });

  it('parses visualTraits, referenceTraits, and productImageEdits cleanly with legacy defaults', () => {
    const plan = parseVideoPromptPlan({
      schemaVersion: '2.0',
      cast: [
        {
          name: 'AI Host',
          visualSource: 'ai',
          visualTraits: '  หญิงไทยวัย 25 หุ่นอวบ ผมประบ่า  ',
          voiceSource: 'ai',
        },
        {
          name: 'Saved Host',
          visualSource: 'saved',
          imageUrl: 'https://cdn.example.com/host.jpg',
          referenceTraits: ['face', 'BODY', 'invalid', 'face'],
          voiceSource: 'ai',
        },
      ],
      productImageEdits: ['crop_head', 'BLUR_FACE', 'none', 'unknown', ''],
    });

    expect(plan.cast[0].visualTraits).toBe('หญิงไทยวัย 25 หุ่นอวบ ผมประบ่า');
    expect(plan.cast[0].referenceTraits).toBeUndefined();
    expect(plan.cast[1].referenceTraits).toEqual(['face', 'body']);
    expect(plan.productImageEdits).toEqual(['crop_head', 'blur_face', 'none', 'none', 'none']);

    const legacy = parseVideoPromptPlan({
      schemaVersion: '2.0',
      cast: [{ name: 'Legacy', visualSource: 'saved', imageUrl: 'https://cdn.example.com/l.jpg', voiceSource: 'ai' }],
    });
    expect(legacy.cast[0].visualTraits).toBeUndefined();
    expect(legacy.cast[0].referenceTraits).toBeUndefined();
    expect(legacy.productImageEdits).toEqual([]);
    expect(emptyVideoPromptPlan.productImageEdits).toEqual([]);
  });
});

describe('v2.5 chronological 2-type screenplay beats', () => {
  it('parses shots that omit legacy action and camera fields', () => {
    const plan = parseVideoPromptPlan({
      schemaVersion: '2.0',
      shots: [
        {
          index: 1,
          startSec: 0,
          endSec: 5,
          beats: [
            { type: 'direction', text: 'Medium shot, upbeat music cuts abruptly. She smiles as camera zooms in {sparkle chime}.' },
            { type: 'line', speaker: 'Mai', mode: 'synced', delivery: 'smiling', text: 'หวานแบบฝรั่งเศสเลยเนอะ' },
          ],
        },
      ],
    });
    expect(plan.shots).toHaveLength(1);
    expect(plan.shots[0].action).toBeUndefined();
    expect(plan.shots[0].camera).toBeUndefined();
    expect(plan.shots[0].beats).toEqual([
      {
        type: 'direction',
        text: 'Medium shot, upbeat music cuts abruptly. She smiles as camera zooms in {sparkle chime}.',
      },
      {
        type: 'line',
        speaker: 'Mai',
        mode: 'synced',
        delivery: 'smiling',
        text: 'หวานแบบฝรั่งเศสเลยเนอะ',
      },
    ]);
  });

  it('defaults omitted beat.type to direction when parsing', () => {
    const plan = parseVideoPromptPlan({
      shots: [
        {
          index: 1,
          startSec: 0,
          endSec: 4,
          beats: [{ text: 'Close-up of bottle on marble table.' }],
        },
      ],
    });
    expect(plan.shots[0].beats).toEqual([
      { type: 'direction', text: 'Close-up of bottle on marble table.' },
    ]);
  });

  it('preserves v2.5 direction and line beats in exact chronological order', () => {
    const beats = normalizeShotBeats({
      beats: [
        { type: 'direction', text: 'Music stops. She lifts the cup.' },
        { type: 'line', speaker: 'Mai', mode: 'inner_monologue', delivery: 'quiet', text: 'หอมจัง' },
        { type: 'direction', text: 'She lowers the cup and turns to camera.' },
        { type: 'line', speaker: 'Mai', mode: 'synced', delivery: 'bright', text: 'ต้องลองแล้ว!' },
      ],
    });
    expect(beats).toEqual([
      { type: 'direction', text: 'Music stops. She lifts the cup.' },
      { type: 'line', speaker: 'Mai', mode: 'inner_monologue', delivery: 'quiet', text: 'หอมจัง' },
      { type: 'direction', text: 'She lowers the cup and turns to camera.' },
      { type: 'line', speaker: 'Mai', mode: 'synced', delivery: 'bright', text: 'ต้องลองแล้ว!' },
    ]);
  });

  it('normalizes legacy action and sfx beats to direction (wrapping sfx in braces without doubling)', () => {
    const beats = normalizeShotBeats({
      beats: [
        { type: 'action', text: 'Picks up the serum bottle' },
        { type: 'sfx', text: 'crisp glass clink' },
        { type: 'sfx', text: '{already wrapped}' },
        { type: 'line', speaker: 'Host', mode: 'offscreen', text: 'นุ่มมากเลย' },
      ],
    });
    expect(beats).toEqual([
      { type: 'direction', text: 'Picks up the serum bottle' },
      { type: 'direction', text: '{crisp glass clink}' },
      { type: 'direction', text: '{already wrapped}' },
      { type: 'line', speaker: 'Host', mode: 'offscreen', text: 'นุ่มมากเลย' },
    ]);
  });

  it('synthesizes direction + line beats for legacy flat shots', () => {
    const beats = normalizeShotBeats({
      camera: 'Medium close-up',
      action: 'She applies serum',
      audio: 'Soft morning ambience',
      dialogue: 'เช้านี้ผิวสดใส',
    });
    expect(beats).toEqual([
      {
        type: 'direction',
        text: 'Medium close-up · She applies serum · Soft morning ambience',
      },
      { type: 'line', mode: 'synced', text: 'เช้านี้ผิวสดใส' },
    ]);
  });

  it('omits line beat for silent legacy shots', () => {
    expect(
      normalizeShotBeats({
        action: 'Hands unbox the bottle',
        audio: '{crisp paper tear}',
        dialogue: '(เงียบ ไม่มีบทพูด)',
      }),
    ).toEqual([
      { type: 'direction', text: 'Hands unbox the bottle · {crisp paper tear}' },
    ]);

    expect(
      normalizeShotBeats({
        action: 'Confident spin in studio light',
        dialogue: 'none',
      }),
    ).toEqual([
      { type: 'direction', text: 'Confident spin in studio light' },
    ]);
  });
});

describe('parseVideoPromptPlan storyboardGrid fields', () => {
  it('parses ready/generating/failed storyboardGrid fields', () => {
    const ready = parseVideoPromptPlan({
      projectId: 'p-grid',
      revision: 1,
      status: 'draft',
      storyboardGridUrl: 'https://cdn.example.com/grid.png',
      storyboardGridStatus: 'ready',
      storyboardGridModel: 'meta/muse-image-2.0/edit',
    });
    expect(ready.storyboardGridUrl).toBe('https://cdn.example.com/grid.png');
    expect(ready.storyboardGridStatus).toBe('ready');
    expect(ready.storyboardGridModel).toBe('meta/muse-image-2.0/edit');
    expect(ready.storyboardGridError).toBe('');

    const failed = parseVideoPromptPlan({
      projectId: 'p-grid-fail',
      revision: 1,
      status: 'draft',
      storyboardGridStatus: 'failed',
      storyboardGridError: 'timeout',
    });
    expect(failed.storyboardGridStatus).toBe('failed');
    expect(failed.storyboardGridError).toBe('timeout');

    const unknown = parseVideoPromptPlan({
      projectId: 'p-grid-unk',
      revision: 1,
      status: 'draft',
      storyboardGridStatus: 'bogus',
    });
    expect(unknown.storyboardGridStatus).toBe('');
  });
});

describe('sceneImageUrl and sceneDescription support', () => {
  it('parses scene reference fields and orders scene_image after character_image', () => {
    const plan = parseVideoPromptPlan({
      projectId: 'p-scene',
      revision: 1,
      status: 'draft',
      sceneImageUrl: 'https://cdn.example.com/cafe.jpg',
      sceneDescription: 'คาเฟ่แสงบ่าย',
    });
    expect(plan.sceneImageUrl).toBe('https://cdn.example.com/cafe.jpg');
    expect(plan.sceneDescription).toBe('คาเฟ่แสงบ่าย');

    const refs = buildDeterministicReferences({
      productImages: ['https://cdn.example.com/prod.jpg'],
      characterImageUrl: 'https://cdn.example.com/char.jpg',
      sceneImageUrl: 'https://cdn.example.com/cafe.jpg',
      voiceAudioUrl: 'https://cdn.example.com/voice.wav',
    });
    expect(refs).toEqual([
      { type: 'product_image', url: 'https://cdn.example.com/prod.jpg' },
      { type: 'character_image', url: 'https://cdn.example.com/char.jpg' },
      { type: 'scene_image', url: 'https://cdn.example.com/cafe.jpg' },
      { type: 'voice_audio', url: 'https://cdn.example.com/voice.wav' },
    ]);
  });
});
