import { describe, expect, it } from 'vitest';
import {
  MAX_PRODUCT_IMAGES,
  MAX_PROMPT_CHARS,
  MAX_TOTAL_IMAGES,
  buildShotsFromScenes,
  parseHappyWanPrompt,
  updateShotInPrompt,
} from './happyWanPromptParser';

const bracketPrompt = [
  '[OVERVIEW]',
  'A calm morning routine reel showing the serum as part of daily care.',
  '',
  '[REFERENCE MAPPING]',
  '- @Image1 Role: product hero shot',
  '  Retain: bottle shape and label position',
  '  Ignore: background clutter',
  '- @Image2 Role: hand holding bottle',
  '  Retain: hand pose',
  '  Ignore: ring on finger',
  '',
  '[OVERALL SETUP]',
  'Scene: bright bedroom at sunrise. Subject: young Thai woman in cream tones.',
  '',
  '[OBJECT & PHYSICS LOCKS]',
  'EXACTLY ONE serum bottle. Liquid flows downward by gravity only.',
  '',
  '[ACTION-SPEECH LOCK]',
  'Never write dialogue while the mouth is covered.',
  '',
  '[SHOT 1 (0.0-4.5s) - HOOK]',
  '- Framing: Medium close-up',
  '- Action: She picks up the serum bottle',
  '- Camera: slow push-in',
  '- Dialogue: เช้าที่ดี เริ่มจากการดูแลตัวเอง',
  '- Audio: soft morning ambience',
  '',
  '[SHOT 2 (4.5-9.0s) - PRODUCT]',
  '- Framing: Product close-up',
  '- Action: She applies serum to her cheek',
  '- Camera: gentle pan',
  '- Dialogue: เพิ่มช่วงเวลาดี ๆ ให้ Routine',
  '- Audio: bottle cap click',
  '',
  '[NEGATIVE PROMPT]',
  'no subtitles, no watermark, no invented label text',
].join('\n');

const markdownPrompt = [
  '## Overview',
  'A calm morning routine reel.',
  '',
  '## Reference Mapping',
  '- @Image1 Role: product hero',
  '  Retain: bottle shape',
  '  Ignore: background',
  '',
  '## Overall Setup',
  'Scene: bright bedroom. Subject: young Thai woman.',
  '',
  '## Object & Physics Locks',
  'EXACTLY ONE bottle.',
  '',
  '## Action-Speech Lock',
  'No dialogue while mouth covered.',
  '',
  '## Shot 1 (0.0-4.5s): HOOK',
  '- Framing: Medium close-up',
  '- Action: She picks up the bottle',
  '- Camera: slow push-in',
  '- Dialogue: เช้าที่ดี',
  '- Audio: soft ambience',
  '',
  '## Shot 2 (4.5-9.0s): PRODUCT',
  '- Framing: Product close-up',
  '- Action: She applies serum',
  '- Camera: gentle pan',
  '- Dialogue: เพิ่มช่วงเวลาดี ๆ',
  '- Audio: cap click',
  '',
  '## Negative Prompt',
  'no subtitles, no watermark',
].join('\n');

describe('parseHappyWanPrompt', () => {
  it('parses bracket-format sections and shots', () => {
    const parsed = parseHappyWanPrompt(bracketPrompt);
    expect(parsed.parsedOk).toBe(true);
    expect(parsed.overview).toContain('morning routine reel');
    expect(parsed.sceneAndSubject).toContain('bright bedroom');
    expect(parsed.refMappings).toHaveLength(2);
    expect(parsed.refMappings[0].code).toBe('@Image1');
    expect(parsed.refMappings[0].retain).toContain('bottle shape');
    expect(parsed.refMappings[0].ignore).toContain('background clutter');
    expect(parsed.shots).toHaveLength(2);
    expect(parsed.shots[0].index).toBe(1);
    expect(parsed.shots[0].tag).toBe('HOOK');
    expect(parsed.shots[0].startSec).toBe(0);
    expect(parsed.shots[0].endSec).toBe(4.5);
    expect(parsed.shots[0].dialogue).toContain('เช้าที่ดี');
    expect(parsed.shots[1].action).toContain('applies serum');
    expect(parsed.guardrailsRaw).toContain('EXACTLY ONE serum bottle');
    expect(parsed.guardrailsRaw).toContain('mouth is covered');
    expect(parsed.negativePrompt).toContain('no subtitles');
    expect(parsed.rawText).toBe(bracketPrompt);
  });

  it('parses Markdown headings from System Prompt v2', () => {
    const parsed = parseHappyWanPrompt(markdownPrompt);
    expect(parsed.parsedOk).toBe(true);
    expect(parsed.overview).toContain('morning routine reel');
    expect(parsed.shots).toHaveLength(2);
    expect(parsed.shots[0].tag).toBe('HOOK');
    expect(parsed.shots[0].dialogue).toContain('เช้าที่ดี');
    expect(parsed.negativePrompt).toContain('no subtitles');
  });

  it('falls back gracefully when no shot can be parsed', () => {
    const raw = 'Some free-form prompt without any recognizable sections.';
    const parsed = parseHappyWanPrompt(raw);
    expect(parsed.parsedOk).toBe(false);
    expect(parsed.shots).toHaveLength(0);
    expect(parsed.rawText).toBe(raw);
  });

  it('exposes the documented limits', () => {
    expect(MAX_PROMPT_CHARS).toBe(25000);
    expect(MAX_PRODUCT_IMAGES).toBe(10);
    expect(MAX_TOTAL_IMAGES).toBe(50);
  });
});

describe('updateShotInPrompt', () => {
  it('patches only the target shot and preserves everything else', () => {
    const next = updateShotInPrompt(bracketPrompt, 2, {
      action: 'She dabs serum gently',
      dialogue: 'ทาให้ทั่วใบหน้า',
      camera: 'static close-up',
    });
    const parsed = parseHappyWanPrompt(next);
    expect(parsed.shots[1].action).toBe('She dabs serum gently');
    expect(parsed.shots[1].dialogue).toBe('ทาให้ทั่วใบหน้า');
    expect(parsed.shots[1].camera).toBe('static close-up');
    // Other shot untouched.
    expect(parsed.shots[0].action).toContain('picks up the serum bottle');
    expect(parsed.shots[0].dialogue).toContain('เช้าที่ดี');
    // Sections preserved 100%.
    expect(parsed.overview).toContain('morning routine reel');
    expect(parsed.refMappings).toHaveLength(2);
    expect(parsed.guardrailsRaw).toContain('EXACTLY ONE serum bottle');
    expect(parsed.negativePrompt).toContain('no subtitles, no watermark, no invented label text');
  });

  it('patches only the provided fields', () => {
    const next = updateShotInPrompt(bracketPrompt, 1, { dialogue: 'บทพูดใหม่' });
    const parsed = parseHappyWanPrompt(next);
    expect(parsed.shots[0].dialogue).toBe('บทพูดใหม่');
    expect(parsed.shots[0].action).toContain('picks up the serum bottle');
    expect(parsed.shots[0].camera).toBe('slow push-in');
  });

  it('returns the raw text unchanged for an unknown shot index', () => {
    const next = updateShotInPrompt(bracketPrompt, 99, { action: 'x' });
    expect(next).toBe(bracketPrompt);
  });

  it('appends an edited shot block when the prompt had no shot headings', () => {
    const plain = 'Create a calm 9:16 video.';
    const next = updateShotInPrompt(plain, 1, { dialogue: 'สวัสดีค่ะ' });
    expect(next).toContain('[SHOT 1 — EDITED]');
    expect(next).toContain('Dialogue: สวัสดีค่ะ');
  });
});

describe('buildShotsFromScenes', () => {
  it('synthesizes cumulative time ranges and shot fields from plan scenes', () => {
    const shots = buildShotsFromScenes(
      [
        {
          id: 'scene-01',
          purpose: 'HOOK',
          durationSeconds: 5,
          visualAction: 'เปิดม่านตอนเช้า',
          camera: 'slow push-in',
          voiceover: 'เช้าที่ดีเริ่มที่บ้าน',
          onScreenText: '',
          r2vPrompt: 'prompt 1',
        },
        {
          id: 'scene-02',
          purpose: 'CTA',
          durationSeconds: 7.5,
          visualAction: 'ยิ้มให้กล้อง',
          camera: 'static',
          voiceover: 'ดูรายละเอียดได้เลย',
          onScreenText: '',
          r2vPrompt: 'prompt 2',
        },
      ],
      'room tone',
    );
    expect(shots).toHaveLength(2);
    expect(shots[0]).toMatchObject({
      index: 1,
      label: 'Shot 1',
      range: '0.0–5.0s',
      tag: 'HOOK',
      action: 'เปิดม่านตอนเช้า',
      dialogue: 'เช้าที่ดีเริ่มที่บ้าน',
      audio: 'room tone',
    });
    expect(shots[1]).toMatchObject({
      index: 2,
      label: 'Shot 2',
      range: '5.0–12.5s',
      tag: 'CTA',
    });
  });

  it('returns an empty array when given no scenes', () => {
    expect(buildShotsFromScenes([])).toEqual([]);
  });
});

describe('parseHappyWanPrompt — Go assembler output (guide §3)', () => {
  const assembledPrompt = [
    '[OVERVIEW]',
    '9:16 vertical short-form affiliate video (15s total, 2 shots, generate_audio enabled).',
    'โมเมนต์เช้าที่ดูแลตัวเองด้วยเซรั่มอย่างเป็นธรรมชาติ',
    '',
    '[REFERENCE MAPPING]',
    '- @Image1:',
    '  Role: Product reference',
    '  Retain: Exact bottle shape, color, and authentic logo',
    '  Ignore: Discount badges and store background',
    '',
    '[OVERALL SETUP]',
    'warm bedroom light, cream and green palette',
    'Character Lock: young Thai woman, cream knit top',
    '',
    '[SHOT 1 (0.0–5.0s) — HOOK]',
    '- Action: She pulls the curtain open, then picks up the serum bottle',
    '- Camera: Medium close-up, slow push-in',
    '- Dialogue: เช้านี้ผิวดูสดใสขึ้นเยอะ',
    '- Audio: Soft morning ambience',
    '',
    '[SHOT 2 (5.0–10.0s) — PRODUCT]',
    '- Action: She dispenses one drop of serum onto her fingertip',
    '- Camera: Product close-up, gentle pan',
    '- Dialogue: เนื้อบางเบา ซึมไวมาก',
    '- Audio: Liquid drop SFX',
    '',
    '[OBJECT & PHYSICS LOCKS]',
    '- 1x serum bottle (@Image1): starts on desk, held in shot 2, ends on desk',
    '- Obey real-world gravity, contact points, weight transfer, and hinge/liquid physics.',
    '',
    '[ACTION-SPEECH LOCK]',
    '- Characters never speak while food, liquid, utensils, or objects cover the mouth.',
    '',
    '[NEGATIVE PROMPT]',
    '- No on-frame subtitles, captions, UI overlays, watermarks, price tags, promo badges, or invented logos.',
  ].join('\n');

  it('parses the assembled prompt with parsedOk and accurate fields', () => {
    const parsed = parseHappyWanPrompt(assembledPrompt);
    expect(parsed.parsedOk).toBe(true);
    expect(parsed.overview).toContain('9:16 vertical short-form affiliate video (15s total');
    expect(parsed.refMappings).toHaveLength(1);
    expect(parsed.refMappings[0]).toMatchObject({
      code: '@Image1',
      role: 'Product reference',
      retain: 'Exact bottle shape, color, and authentic logo',
      ignore: 'Discount badges and store background',
    });
    expect(parsed.shots).toHaveLength(2);
    expect(parsed.shots[0]).toMatchObject({
      index: 1,
      startSec: 0,
      endSec: 5,
      tag: 'HOOK',
      action: 'She pulls the curtain open, then picks up the serum bottle',
      camera: 'Medium close-up, slow push-in',
      dialogue: 'เช้านี้ผิวดูสดใสขึ้นเยอะ',
      audio: 'Soft morning ambience',
    });
    expect(parsed.shots[1]).toMatchObject({
      index: 2,
      startSec: 5,
      endSec: 10,
      tag: 'PRODUCT',
      dialogue: 'เนื้อบางเบา ซึมไวมาก',
    });
    expect(parsed.guardrailsRaw).toContain('never speak while food, liquid');
    expect(parsed.negativePrompt).toContain('No on-frame subtitles');
  });

  it('parses @Image, @Video, and @Audio entries in [REFERENCE MAPPING]', () => {
    const prompt = [
      '[OVERVIEW]',
      'Demo video.',
      '',
      '[REFERENCE MAPPING]',
      '- @Image1:',
      '  Role: Product reference',
      '  Retain: Shape and logo',
      '  Ignore: Store badge',
      '- @Video1:',
      '  Role: Reference video (00:05–00:10)',
      '  Retain: Demo hand motion',
      '  Ignore: Original product and audio',
      '- @Audio1:',
      '  Role: Character voice reference',
      '  Retain: Voice timbre',
      '  Ignore: Original words',
      '',
      '[SHOT 1 (0.0–5.0s) — HOOK]',
      '- Action: Follow @Video1 demo',
      '- Camera: MCU',
    ].join('\n');
    const parsed = parseHappyWanPrompt(prompt);
    expect(parsed.refMappings.map((m) => m.code)).toEqual(['@Image1', '@Video1', '@Audio1']);
    expect(parsed.refMappings[1].retain).toContain('Demo hand motion');
    expect(parsed.refMappings[2].retain).toContain('Voice timbre');
  });
});

describe('parseHappyWanPrompt — v2.5 chronological beats', () => {
  const v25Prompt = [
    '[OVERVIEW]',
    '9:16 vertical short-form affiliate video (12s total, 2 shots, generate_audio enabled).',
    'A playful cafe taste test with interleaved VO and dialogue.',
    '',
    '[SHOT 1 (0.0–6.0s)]',
    '- Medium full shot, upbeat music playing. Mai spins showing @Image1 skirt. Music stops abruptly. She smiles as camera zooms in {crisp sparkle chime}.',
    '- Mai (smiling, casual): "หวานแบบฝรั่งเศสเลยเนอะ"',
    '- Friend (off-screen, teasing): "จริงดิ ขอชิมมั่ง"',
    '- Mai (inner monologue, no lip-sync, amused): "เสร็จฉันล่ะ"',
    '',
    '[SHOT 2 (6.0–12.0s)]',
    '- Close-up macro pour over ice {gentle liquid splash}.',
    '- Narrator (VO, over visuals, warm calm): "จิบแรกหอมฟุ้งเหมือนนั่งอยู่ปารีส"',
    '- She holds the cup and smiles softly.',
    '',
    'Ending: Hold smile for 0.5s with cup in frame.',
    '',
    '[NEGATIVE PROMPT]',
    '- No on-frame subtitles.',
  ].join('\n');

  it('parses chronological direction and multi-mode line beats accurately', () => {
    const parsed = parseHappyWanPrompt(v25Prompt);
    expect(parsed.parsedOk).toBe(true);
    expect(parsed.shots).toHaveLength(2);

    expect(parsed.shots[0].action).toBe('');
    expect(parsed.shots[0].camera).toBe('');
    expect(parsed.shots[0].beats).toEqual([
      {
        type: 'direction',
        text: 'Medium full shot, upbeat music playing. Mai spins showing @Image1 skirt. Music stops abruptly. She smiles as camera zooms in {crisp sparkle chime}.',
      },
      {
        type: 'line',
        speaker: 'Mai',
        mode: 'synced',
        delivery: 'smiling, casual',
        text: 'หวานแบบฝรั่งเศสเลยเนอะ',
      },
      {
        type: 'line',
        speaker: 'Friend',
        mode: 'offscreen',
        delivery: 'teasing',
        text: 'จริงดิ ขอชิมมั่ง',
      },
      {
        type: 'line',
        speaker: 'Mai',
        mode: 'inner_monologue',
        delivery: 'amused',
        text: 'เสร็จฉันล่ะ',
      },
    ]);

    expect(parsed.shots[1].beats).toEqual([
      {
        type: 'direction',
        text: 'Close-up macro pour over ice {gentle liquid splash}.',
      },
      {
        type: 'line',
        speaker: 'Narrator',
        mode: 'vo',
        delivery: 'warm calm',
        text: 'จิบแรกหอมฟุ้งเหมือนนั่งอยู่ปารีส',
      },
      {
        type: 'direction',
        text: 'She holds the cup and smiles softly.',
      },
    ]);
  });

  it('keeps beats undefined for legacy flat prompts without chronological beat lines', () => {
    const parsed = parseHappyWanPrompt(bracketPrompt);
    expect(parsed.shots[0].beats).toBeUndefined();
    expect(parsed.shots[1].beats).toBeUndefined();
  });

  it('parses speaker lines without delivery parentheses', () => {
    const prompt = [
      '[SHOT 1 (0.0–5.0s)]',
      '- Static medium shot.',
      '- Mai: "สวัสดีค่ะ"',
      '- Friend (off-screen): "หวัดดีจ้า"',
      '- Narrator (VO): "เริ่มกันเลย"',
    ].join('\n');
    const parsed = parseHappyWanPrompt(prompt);
    expect(parsed.shots[0].beats).toEqual([
      { type: 'direction', text: 'Static medium shot.' },
      { type: 'line', speaker: 'Mai', mode: 'synced', text: 'สวัสดีค่ะ' },
      { type: 'line', speaker: 'Friend', mode: 'offscreen', text: 'หวัดดีจ้า' },
      { type: 'line', speaker: 'Narrator', mode: 'vo', text: 'เริ่มกันเลย' },
    ]);
  });
});
