import { describe, expect, it } from 'vitest';
import { parseHappyWanPrompt } from '../parser/happyWanPromptParser';
import { hasBlockingLintError, runPromptLint } from './promptLint';

const basePrompt = [
  '[OVERVIEW]',
  'Morning routine reel.',
  '',
  '[SHOT 1 (0.0-5.0s) - HOOK]',
  '- Action: She picks up the bottle',
  '- Dialogue: เช้าที่ดี',
  '',
  '[SHOT 2 (5.0-10.0s) - PRODUCT]',
  '- Action: She applies serum',
  '- Dialogue: เพิ่มช่วงเวลาดี ๆ',
  '',
  '[NEGATIVE PROMPT]',
  'no subtitles, no watermark',
].join('\n');

function lint(overrides: {
  rawPrompt?: string;
  referenceCount?: number;
  durationSeconds?: number;
  hasCharacterImage?: boolean;
  videoReferenceCount?: number;
}) {
  const rawPrompt = overrides.rawPrompt ?? basePrompt;
  return runPromptLint({
    rawPrompt,
    parsed: parseHappyWanPrompt(rawPrompt),
    referenceCount: overrides.referenceCount ?? 2,
    durationSeconds: overrides.durationSeconds ?? 10,
    hasCharacterImage: overrides.hasCharacterImage,
    videoReferenceCount: overrides.videoReferenceCount,
  });
}

describe('runPromptLint', () => {
  it('passes a well-formed prompt with no issues', () => {
    const result = lint({});
    expect(result.issues).toHaveLength(0);
    expect(hasBlockingLintError(result)).toBe(false);
  });

  it('flags char_limit as error above 25,000 characters', () => {
    const long = `${basePrompt}\n${'x'.repeat(25001)}`;
    const result = lint({ rawPrompt: long });
    const issue = result.issues.find((i) => i.rule === 'char_limit');
    expect(issue?.severity).toBe('error');
    expect(hasBlockingLintError(result)).toBe(true);
  });

  it('does not emit reference_quota (enforced by /create and Higgsfield API)', () => {
    for (const count of [0, 50]) {
      const result = lint({ referenceCount: count });
      expect(result.issues.find((i) => i.rule === 'reference_quota')).toBeUndefined();
    }
  });

  it('flags image_tag_bounds as warning when prompt references more images than selected', () => {
    const raw = basePrompt.replace('She applies serum', 'She applies serum from @Image4');
    const result = lint({ rawPrompt: raw, referenceCount: 3 });
    const issue = result.issues.find((i) => i.rule === 'image_tag_bounds');
    expect(issue?.severity).toBe('warning');
    expect(issue?.message).toContain('@Image4');
    expect(hasBlockingLintError(result)).toBe(false);
  });

  it('allows the character sheet slot @ImageN+1 when hasCharacterImage is true', () => {
    const raw3 = basePrompt.replace('She applies serum', 'She applies serum with @Image3');
    expect(
      lint({ rawPrompt: raw3, referenceCount: 2, hasCharacterImage: true }).issues.find(
        (i) => i.rule === 'image_tag_bounds',
      ),
    ).toBeUndefined();
    const raw4 = basePrompt.replace('She applies serum', 'She applies serum with @Image4');
    const issue = lint({ rawPrompt: raw4, referenceCount: 2, hasCharacterImage: true }).issues.find(
      (i) => i.rule === 'image_tag_bounds',
    );
    expect(issue?.severity).toBe('warning');
    expect(issue?.message).toContain('@Image4');
  });

  it('flags timestamp_continuity when shots have a gap', () => {
    const raw = basePrompt.replace('[SHOT 2 (5.0-10.0s)', '[SHOT 2 (12.0-15.0s)');
    const result = lint({ rawPrompt: raw, durationSeconds: 15 });
    const issue = result.issues.find((i) => i.rule === 'timestamp_continuity');
    expect(issue?.severity).toBe('warning');
    expect(issue?.message).toContain('Shot 2');
  });

  it('flags timestamp_continuity when the timeline exceeds the duration', () => {
    const result = lint({ durationSeconds: 8 });
    const issue = result.issues.find((i) => i.rule === 'timestamp_continuity');
    expect(issue?.severity).toBe('warning');
    expect(issue?.message).toContain('10s');
  });

  it('flags thai_speech_pacing when dialogue is too long for the shot', () => {
    const longDialogue = 'ค'.repeat(60);
    const raw = basePrompt.replace('เช้าที่ดี', longDialogue);
    const result = lint({ rawPrompt: raw });
    const issue = result.issues.find((i) => i.rule === 'thai_speech_pacing');
    expect(issue?.severity).toBe('warning');
    expect(issue?.message).toContain('Shot 1');
  });

  it('ignores Thai combining marks, whitespace, and punctuation in thai_speech_pacing', () => {
    const raw = basePrompt.replace(
      'เช้าที่ดี',
      'โห๊ะ! เสื้อตัวนี้ปาดไหล่แล้วโบว์ลายทางนี่คือปังมาก',
    );
    const result = lint({ rawPrompt: raw });
    expect(result.issues.find((i) => i.rule === 'thai_speech_pacing')).toBeUndefined();
  });

  it('ignores multi-speaker attribution labels in thai_speech_pacing', () => {
    const raw = basePrompt.replace(
      'เช้าที่ดี',
      'คนดู (หลังกล้อง): "เสื้อตัวนี้ผ้านุ่มจริงป่ะ?" / ตัวละครหลัก: "นุ่มมากแก ใส่สบายเลย"',
    );
    const result = lint({ rawPrompt: raw });
    expect(result.issues.find((i) => i.rule === 'thai_speech_pacing')).toBeUndefined();
  });

  it('flags video_tag_bounds when prompt references @VideoN beyond attached count', () => {
    const raw = basePrompt.replace('She applies serum', 'Follow @Video2 motion');
    const result = lint({ rawPrompt: raw, videoReferenceCount: 1 });
    const issue = result.issues.find((i) => i.rule === 'video_tag_bounds');
    expect(issue?.severity).toBe('warning');
    expect(issue?.message).toContain('@Video2');
    expect(lint({ rawPrompt: raw, videoReferenceCount: 2 }).issues.find((i) => i.rule === 'video_tag_bounds')).toBeUndefined();
  });

  it('reports system_negative_present as info when the negative prompt is missing', () => {
    const raw = basePrompt.replace('\n[NEGATIVE PROMPT]\nno subtitles, no watermark', '');
    const result = lint({ rawPrompt: raw });
    const issue = result.issues.find((i) => i.rule === 'system_negative_present');
    expect(issue?.severity).toBe('info');
    expect(hasBlockingLintError(result)).toBe(false);
  });
});

describe('hasBlockingLintError', () => {
  it('is false for warnings and info only', () => {
    expect(hasBlockingLintError({ issues: [] })).toBe(false);
    expect(
      hasBlockingLintError({
        issues: [{ rule: 'x', severity: 'warning', message: 'w' }],
      }),
    ).toBe(false);
    expect(
      hasBlockingLintError({
        issues: [{ rule: 'x', severity: 'info', message: 'i' }],
      }),
    ).toBe(false);
  });

  it('is true when any error exists', () => {
    expect(
      hasBlockingLintError({
        issues: [{ rule: 'x', severity: 'error', message: 'e' }],
      }),
    ).toBe(true);
  });
});

describe('runPromptLint — v2.5 chronological beats', () => {
  it('computes thai_speech_pacing from line beats across multi-speaker and VO shots', () => {
    const rawPrompt = [
      '[OVERVIEW]',
      'Short clip.',
      '[NEGATIVE PROMPT]',
      'no subtitles',
    ].join('\n');

    const result = runPromptLint({
      rawPrompt,
      parsed: parseHappyWanPrompt(rawPrompt),
      shots: [
        {
          index: 1,
          label: 'Shot 1',
          range: '0.0–4.0s',
          tag: '',
          startSec: 0,
          endSec: 4,
          framing: '',
          action: '',
          camera: '',
          dialogue: '',
          audio: '',
          beats: [
            { type: 'direction', text: 'Medium shot of @Image1 skirt.' },
            { type: 'line', speaker: 'Mai', mode: 'synced', text: 'ก'.repeat(25) },
            { type: 'line', speaker: 'Narrator', mode: 'vo', text: 'ข'.repeat(25) },
          ],
          rawBlock: '',
        },
      ],
      referenceCount: 1,
      durationSeconds: 4,
    });

    const pacing = result.issues.find((i) => i.rule === 'thai_speech_pacing');
    expect(pacing?.severity).toBe('warning');
    expect(pacing?.message).toContain('Shot 1');
    expect(pacing?.message).toContain('50');
  });

  it('does not trigger thai_speech_pacing for silent direction-only beats even if stale dialogue exists', () => {
    const rawPrompt = '[OVERVIEW]\nASMR\n[NEGATIVE PROMPT]\nno speech';
    const result = runPromptLint({
      rawPrompt,
      parsed: parseHappyWanPrompt(rawPrompt),
      shots: [
        {
          index: 1,
          label: 'Shot 1',
          range: '0.0–3.0s',
          tag: '',
          startSec: 0,
          endSec: 3,
          framing: '',
          action: '',
          camera: '',
          dialogue: 'ก'.repeat(80),
          audio: '',
          beats: [
            { type: 'direction', text: 'Hands tear box open {crisp cardboard tear}.' },
          ],
          rawBlock: '',
        },
      ],
      referenceCount: 1,
      durationSeconds: 3,
    });

    expect(result.issues.find((i) => i.rule === 'thai_speech_pacing')).toBeUndefined();
  });

  it('checks @ImageN and @VideoN bounds inside shot beats even when missing from rawPrompt', () => {
    const rawPrompt = '[OVERVIEW]\nDemo\n[NEGATIVE PROMPT]\nno subtitles';
    const result = runPromptLint({
      rawPrompt,
      parsed: parseHappyWanPrompt(rawPrompt),
      shots: [
        {
          index: 1,
          label: 'Shot 1',
          range: '0.0–5.0s',
          tag: '',
          startSec: 0,
          endSec: 5,
          framing: '',
          action: '',
          camera: '',
          dialogue: '',
          audio: '',
          beats: [
            { type: 'direction', text: 'Show @Image5 while matching @Video3 dance motion.' },
          ],
          rawBlock: '',
        },
      ],
      referenceCount: 2,
      durationSeconds: 5,
      videoReferenceCount: 1,
    });

    expect(result.issues.find((i) => i.rule === 'image_tag_bounds')?.message).toContain('@Image5');
    expect(result.issues.find((i) => i.rule === 'video_tag_bounds')?.message).toContain('@Video3');
  });
});
