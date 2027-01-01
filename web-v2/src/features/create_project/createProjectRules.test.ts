import { describe, expect, it } from 'vitest';
import { snapshotSignature } from './extensionBridge';
import {
  DEFAULT_CHARACTER_REFERENCE_TRAITS,
  MAX_CAST_MEMBERS,
  MAX_PRODUCT_IMAGES,
  MIN_PRODUCT_IMAGES,
  canSelectMoreProductImages,
  createDefaultCastMember,
  createDefaultClipAudio,
  createPresetCastState,
  hasDisallowedTitleChars,
  hasImageBackedCast,
  isSupportedShopeeSnapshotUrl,
  resolveAutoCharacterName,
  resolveGalleryImageSrc,
  sanitizeShopeeTitle,
  validateCastAndClipAudioSubmission,
  validateProductInputSubmission,
} from './createProjectRules';

describe('product image quota', () => {
  it('exposes the documented limits', () => {
    expect(MIN_PRODUCT_IMAGES).toBe(1);
    expect(MAX_PRODUCT_IMAGES).toBe(10);
  });

  it('allows selecting below the quota and blocks at the quota', () => {
    expect(canSelectMoreProductImages(0)).toBe(true);
    expect(canSelectMoreProductImages(1)).toBe(true);
    expect(canSelectMoreProductImages(9)).toBe(true);
    expect(canSelectMoreProductImages(10)).toBe(false);
    expect(canSelectMoreProductImages(11)).toBe(false);
  });
});

describe('isSupportedShopeeSnapshotUrl', () => {
  it('accepts supported Shopee TH product URLs', () => {
    expect(isSupportedShopeeSnapshotUrl('https://shopee.co.th/product/123')).toBe(true);
    expect(isSupportedShopeeSnapshotUrl('https://s.shopee.co.th/abc')).toBe(true);
    expect(isSupportedShopeeSnapshotUrl('https://www.shopee.co.th/x')).toBe(true);
  });

  it('rejects non-Shopee or insecure URLs', () => {
    expect(isSupportedShopeeSnapshotUrl('https://evil.example.com/x')).toBe(false);
    expect(isSupportedShopeeSnapshotUrl('http://shopee.co.th/x')).toBe(false);
    expect(isSupportedShopeeSnapshotUrl('not a url')).toBe(false);
    expect(isSupportedShopeeSnapshotUrl('')).toBe(false);
  });
});

describe('validateProductInputSubmission', () => {
  const valid = {
    hasProduct: true,
    selectedImageCount: 3,
    characterMode: 'ai' as const,
    faceConsent: false,
    hasCharacterImage: false,
  };

  it('accepts a valid AI-mode submission', () => {
    expect(validateProductInputSubmission(valid)).toBeNull();
  });

  it('rejects when no product is synced', () => {
    const message = validateProductInputSubmission({ ...valid, hasProduct: false });
    expect(message).toContain('ยังไม่พบสินค้า');
  });

  it('rejects zero selected images', () => {
    const message = validateProductInputSubmission({ ...valid, selectedImageCount: 0 });
    expect(message).toContain('อย่างน้อย 1 รูป');
  });

  it('rejects more than 10 selected images', () => {
    const message = validateProductInputSubmission({
      ...valid,
      selectedImageCount: 11,
    });
    expect(message).toContain('สูงสุด 10 รูป');
  });

  it('rejects upload mode without a face image', () => {
    const message = validateProductInputSubmission({
      ...valid,
      characterMode: 'upload',
      faceConsent: true,
      hasCharacterImage: false,
    });
    expect(message).toContain('เลือกรูปใบหน้า');
  });

  it('rejects upload mode without face consent', () => {
    const message = validateProductInputSubmission({
      ...valid,
      characterMode: 'upload',
      faceConsent: false,
      hasCharacterImage: true,
    });
    expect(message).toContain('ยืนยันสิทธิ์');
  });

  it('accepts upload mode with image and consent', () => {
    expect(
      validateProductInputSubmission({
        ...valid,
        characterMode: 'upload',
        faceConsent: true,
        hasCharacterImage: true,
      }),
    ).toBeNull();
  });

  it('accepts saved-character mode with a selected character', () => {
    expect(
      validateProductInputSubmission({
        ...valid,
        characterMode: 'saved',
        hasCharacterImage: true,
      }),
    ).toBeNull();
  });

  it('accepts none (off-screen narrator) mode and enforces voice consent for new voice files', () => {
    expect(
      validateProductInputSubmission({
        ...valid,
        characterMode: 'none',
        hasCharacterImage: false,
      }),
    ).toBeNull();
    expect(
      validateProductInputSubmission({
        ...valid,
        characterMode: 'none',
        hasCharacterImage: false,
        hasNewVoiceFile: true,
        voiceConsent: false,
      }),
    ).toContain('ไฟล์เสียง');
    expect(
      validateProductInputSubmission({
        ...valid,
        characterMode: 'none',
        hasCharacterImage: false,
        hasNewVoiceFile: true,
        voiceConsent: true,
      }),
    ).toBeNull();
    // In upload mode, faceConsent covers both face and voice.
    expect(
      validateProductInputSubmission({
        ...valid,
        characterMode: 'upload',
        faceConsent: true,
        hasCharacterImage: true,
        hasNewVoiceFile: true,
        voiceConsent: false,
      }),
    ).toBeNull();
  });

  it('validates videoReferences timeline range and required note for purpose=other', () => {
    expect(
      validateProductInputSubmission({
        ...valid,
        videoReferences: [{ startSec: 10, endSec: 5, purpose: 'demo_action' }],
      }),
    ).toContain('@Video1');
    expect(
      validateProductInputSubmission({
        ...valid,
        videoReferences: [{ startSec: 0, endSec: 50, purpose: 'demo_action' }],
      }),
    ).toContain('45 วินาที');
    expect(
      validateProductInputSubmission({
        ...valid,
        videoReferences: [{ startSec: 5, endSec: 10, purpose: 'other', note: '   ' }],
      }),
    ).toContain('รายละเอียด');
    expect(
      validateProductInputSubmission({
        ...valid,
        videoReferences: [{ startSec: 5, endSec: 10, purpose: 'demo_action', note: 'pouring fries' }],
      }),
    ).toBeNull();
  });

  it('rejects empty or noisy productTitle when provided', () => {
    expect(validateProductInputSubmission({ ...valid, productTitle: '   ' })).toContain('ชื่อสินค้า');
    expect(validateProductInputSubmission({ ...valid, productTitle: 'Matcha ミニ 🍵' })).toContain('Emoji');
    expect(validateProductInputSubmission({ ...valid, productTitle: 'Matcha Latte ผงชาเขียว' })).toBeNull();
  });
});

describe('sanitizeShopeeTitle & hasDisallowedTitleChars', () => {
  it('strips emojis, Japanese/Chinese scripts, and noisy brackets/pipes', () => {
    expect(
      sanitizeShopeeTitle('【พร้อมส่ง】Mini ミニ Matcha Latte 🍵 | ผงชาเขียว 3in1 (สูตรพร้อมชง) 🔥'),
    ).toBe('พร้อมส่ง Mini Matcha Latte ผงชาเขียว 3in1 (สูตรพร้อมชง)');
  });

  it('detects emojis and non-Thai/non-English scripts', () => {
    expect(hasDisallowedTitleChars('Mini ミニ Matcha')).toBe(true);
    expect(hasDisallowedTitleChars('Matcha 🍵')).toBe(true);
    expect(hasDisallowedTitleChars('เตียงพับ iF 中文')).toBe(true);
    expect(hasDisallowedTitleChars('Matcha Latte ผงชาเขียว 3in1')).toBe(false);
    expect(hasDisallowedTitleChars('iF เตียงพับได้ 75cm')).toBe(false);
  });
});

describe('resolveGalleryImageSrc', () => {
  it('passes blob: and data: URLs through unchanged', () => {
    expect(resolveGalleryImageSrc('blob:https://app.example.com/abc-123')).toBe(
      'blob:https://app.example.com/abc-123',
    );
    expect(resolveGalleryImageSrc('data:image/jpeg;base64,AAAA')).toBe(
      'data:image/jpeg;base64,AAAA',
    );
  });

  it('passes non-Shopee https URLs through unchanged', () => {
    expect(
      resolveGalleryImageSrc('https://cdn.provider.example.com/uploads/x.jpg'),
    ).toBe('https://cdn.provider.example.com/uploads/x.jpg');
  });

  it('passes Shopee-host URLs without /file/ through unchanged', () => {
    expect(
      resolveGalleryImageSrc('https://shopee.co.th/product/1/2'),
    ).toBe('https://shopee.co.th/product/1/2');
  });

  it('rebuilds Shopee hashes into clean CDN URLs', () => {
    expect(resolveGalleryImageSrc('th-abc123')).toBe(
      'https://cf.shopee.co.th/file/th-abc123.webp',
    );
  });

  it('rebuilds Shopee /file/ URLs into clean CDN URLs', () => {
    expect(
      resolveGalleryImageSrc(
        'https://down-th.img.susercontent.com/file/th-abc123@resize_w640_nl.webp',
      ),
    ).toBe('https://cf.shopee.co.th/file/th-abc123.webp');
  });

  it('returns empty input unchanged', () => {
    expect(resolveGalleryImageSrc('')).toBe('');
  });
});

describe('resolveAutoCharacterName', () => {
  const fixedNow = new Date(2026, 11, 27, 9, 5);

  it('uses trimmed custom name and clamps to 60 characters', () => {
    expect(resolveAutoCharacterName('  พรีเซนเตอร์หลัก  ', 'IMG_1234.jpg', fixedNow)).toBe(
      'พรีเซนเตอร์หลัก',
    );
    const longName = 'ก'.repeat(75);
    expect(resolveAutoCharacterName(longName, null, fixedNow)).toHaveLength(60);
  });

  it('derives a clean name from meaningful filenames', () => {
    expect(resolveAutoCharacterName('', 'my_presenter-01.png', fixedNow)).toBe(
      'my presenter 01',
    );
    expect(resolveAutoCharacterName('   ', 'คุณแอน__รีวิว.webp', fixedNow)).toBe(
      'คุณแอน รีวิว',
    );
  });

  it('falls back to timestamped Thai default when filename is missing or generic', () => {
    expect(resolveAutoCharacterName('', null, fixedNow)).toBe('ตัวละครของฉัน 27/12 09:05');
    expect(resolveAutoCharacterName('', 'IMG_20261227.jpg', fixedNow)).toBe(
      'ตัวละครของฉัน 27/12 09:05',
    );
    expect(resolveAutoCharacterName('', 'image.png', fixedNow)).toBe(
      'ตัวละครของฉัน 27/12 09:05',
    );
    expect(resolveAutoCharacterName('', '12345.webp', fixedNow)).toBe(
      'ตัวละครของฉัน 27/12 09:05',
    );
  });
});

describe('snapshotSignature', () => {
  const base = {
    url: 'https://shopee.co.th/product/1/2',
    shopId: '1',
    itemId: '2',
    title: 'Matcha Latte',
    description: '',
    media: [{ hash: 'th-aaa' }, { hash: 'th-bbb' }],
  };

  it('produces identical signatures for identical snapshots', () => {
    expect(snapshotSignature(base)).toBe(snapshotSignature({ ...base, media: [...base.media] }));
  });

  it('changes when product ID, title, or media list changes', () => {
    expect(snapshotSignature(base)).not.toBe(snapshotSignature({ ...base, itemId: '3' }));
    expect(snapshotSignature(base)).not.toBe(snapshotSignature({ ...base, title: 'Coffee' }));
    expect(snapshotSignature(base)).not.toBe(
      snapshotSignature({ ...base, media: [{ hash: 'th-aaa' }] }),
    );
  });
});

describe('v2.4 cast[] & clipAudio validation and preset defaults', () => {
  it('enforces max 5 cast members, face consent, and explicit voice consent (respecting noSpeech)', () => {
    const baseAudio = createDefaultClipAudio();
    expect(validateCastAndClipAudioSubmission([], baseAudio)).toBeNull();
    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({ id: '1' }),
          createDefaultCastMember({ id: '2' }),
          createDefaultCastMember({ id: '3' }),
          createDefaultCastMember({ id: '4' }),
          createDefaultCastMember({ id: '5' }),
        ],
        baseAudio,
      ),
    ).toBeNull();
    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({ id: '1' }),
          createDefaultCastMember({ id: '2' }),
          createDefaultCastMember({ id: '3' }),
          createDefaultCastMember({ id: '4' }),
          createDefaultCastMember({ id: '5' }),
          createDefaultCastMember({ id: '6' }),
        ],
        baseAudio,
      ),
    ).toContain(`สูงสุด ${MAX_CAST_MEMBERS}`);

    expect(
      validateCastAndClipAudioSubmission(
        [createDefaultCastMember({ name: 'เมย์', visualSource: 'upload', imageUrl: 'blob:x', faceConsent: false })],
        baseAudio,
      ),
    ).toContain('รูปใบหน้า');

    // Uploading both a new face image AND a new audio file requires BOTH faceConsent and voiceConsent.
    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({
            name: 'เมย์',
            visualSource: 'upload',
            imageUrl: 'blob:img',
            faceConsent: true,
            voiceSource: 'vocal_track',
            audioUrl: 'blob:aud',
            hasNewAudioFile: true,
            voiceConsent: false,
          }),
        ],
        baseAudio,
      ),
    ).toContain('ไฟล์เสียง');

    // When noSpeech is enabled, cast/narrator audio checks are skipped while BGM ref is still validated.
    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({
            name: 'เมย์',
            visualSource: 'saved',
            imageUrl: 'https://cdn.example.com/may.jpg',
            voiceSource: 'vocal_track',
            audioUrl: null,
          }),
        ],
        createDefaultClipAudio({
          noSpeech: true,
          narrator: { enabled: true, source: 'voice_reference', audioUrl: null },
          bgm: { mode: 'ai' },
        }),
      ),
    ).toBeNull();
    expect(
      validateCastAndClipAudioSubmission(
        [],
        createDefaultClipAudio({
          noSpeech: true,
          bgm: { mode: 'bgm_reference', audioUrl: 'blob:bgm', hasNewAudioFile: true, voiceConsent: false },
        }),
      ),
    ).toContain('ไฟล์เพลง');

    // Saved character with bound voice does not require re-checking voiceConsent.
    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({
            name: 'เมย์',
            visualSource: 'saved',
            imageUrl: 'https://cdn.example.com/may.jpg',
            voiceSource: 'voice_reference',
            audioUrl: 'https://cdn.example.com/may.wav',
            hasNewAudioFile: false,
            voiceConsent: false,
          }),
        ],
        baseAudio,
      ),
    ).toBeNull();

    // Narrator & BGM reference require audioUrl and consent for new files.
    expect(
      validateCastAndClipAudioSubmission(
        [],
        createDefaultClipAudio({
          narrator: { enabled: true, source: 'voice_reference', audioUrl: null },
        }),
      ),
    ).toContain('เสียงผู้บรรยาย');
    expect(
      validateCastAndClipAudioSubmission(
        [],
        createDefaultClipAudio({
          bgm: { mode: 'bgm_reference', audioUrl: 'blob:bgm', hasNewAudioFile: true, voiceConsent: false },
        }),
      ),
    ).toContain('ไฟล์เพลง');
  });

  it('produces sensible v2.4 preset cast/clipAudio defaults with noSpeech', () => {
    const asmr = createPresetCastState('unboxing-asmr');
    expect(asmr.cast).toHaveLength(0);
    expect(asmr.clipAudio.noSpeech).toBe(true);
    expect(asmr.clipAudio.bgm.mode).toBe('none');
    expect(asmr.clipAudio.narrator.enabled).toBe(false);

    const dance = createPresetCastState('allure-dance');
    expect(dance.cast).toHaveLength(1);
    expect(dance.clipAudio.noSpeech).toBe(true);
    expect(dance.clipAudio.bgm.mode).toBe('ai');

    const productDemo = createPresetCastState('product-demo');
    expect(productDemo.cast).toHaveLength(1);
    expect(productDemo.cast[0].visualSource).toBe('ai');
    expect(productDemo.clipAudio.noSpeech).toBe(false);
    expect(productDemo.clipAudio.bgm.mode).toBe('ai');

    const povReview = createPresetCastState('pov-review');
    expect(povReview.cast).toHaveLength(1);
    expect(povReview.cast[0].visualSource).toBe('offscreen');
    expect(povReview.clipAudio.noSpeech).toBe(false);
    expect(povReview.clipAudio.bgm.mode).toBe('none');

    const beforeAfter = createPresetCastState('before-after');
    expect(beforeAfter.cast).toHaveLength(1);
    expect(beforeAfter.clipAudio.noSpeech).toBe(false);
    expect(beforeAfter.clipAudio.bgm.prompt).toBe('');

    const customBgm = createDefaultClipAudio({
      bgm: { mode: 'ai', prompt: 'ป๊อปจังหวะสนุก' },
    });
    expect(customBgm.bgm.prompt).toBe('ป๊อปจังหวะสนุก');
  });

  it('initializes visualTraits and referenceTraits defaults and validates trait rules', () => {
    const def = createDefaultCastMember();
    expect(def.visualTraits).toBe('');
    expect(def.referenceTraits).toEqual(DEFAULT_CHARACTER_REFERENCE_TRAITS);
    expect(DEFAULT_CHARACTER_REFERENCE_TRAITS).toEqual(['face', 'hair', 'body']);

    const baseAudio = createDefaultClipAudio();

    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({
            visualSource: 'saved',
            imageUrl: 'https://cdn.example.com/may.jpg',
            referenceTraits: [],
          }),
        ],
        baseAudio,
      ),
    ).toBe('กรุณาเลือกอย่างน้อย 1 ส่วนที่ต้องการใช้จากรูปตัวละคร (ใบหน้า / ทรงผม / รูปร่าง)');

    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({
            visualSource: 'upload',
            imageUrl: 'blob:face',
            faceConsent: true,
            referenceTraits: [],
          }),
        ],
        baseAudio,
      ),
    ).toBe('กรุณาเลือกอย่างน้อย 1 ส่วนที่ต้องการใช้จากรูปตัวละคร (ใบหน้า / ทรงผม / รูปร่าง)');

    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({
            visualSource: 'ai',
            visualTraits: 'ก'.repeat(301),
          }),
        ],
        baseAudio,
      ),
    ).toBe('คำอธิบายลักษณะตัวละครต้องไม่เกิน 300 ตัวอักษร');

    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({
            visualSource: 'ai',
            visualTraits: `  ${'ก'.repeat(300)}  `,
          }),
        ],
        baseAudio,
      ),
    ).toBeNull();

    expect(
      validateCastAndClipAudioSubmission(
        [
          createDefaultCastMember({
            visualSource: 'saved',
            imageUrl: 'https://cdn.example.com/may.jpg',
            referenceTraits: ['body'],
          }),
        ],
        baseAudio,
      ),
    ).toBeNull();

    expect(hasImageBackedCast([])).toBe(false);
    expect(hasImageBackedCast([createDefaultCastMember({ visualSource: 'ai' })])).toBe(false);
    expect(
      hasImageBackedCast([
        createDefaultCastMember({ visualSource: 'offscreen', imageUrl: 'https://cdn.example.com/x.jpg' }),
      ]),
    ).toBe(false);
    expect(
      hasImageBackedCast([
        createDefaultCastMember({ visualSource: 'saved', imageUrl: 'https://cdn.example.com/x.jpg' }),
      ]),
    ).toBe(true);
    expect(
      hasImageBackedCast([
        createDefaultCastMember({ visualSource: 'upload', imageUrl: 'blob:x' }),
      ]),
    ).toBe(true);
  });
});
