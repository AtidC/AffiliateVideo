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
    expect(MAX_PRODUCT_IMAGES).toBe(49);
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
