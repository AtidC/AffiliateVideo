import { describe, expect, it } from 'vitest';
import {
  computeFaceHidePlan,
  deriveAutoFaceHideMode,
  resolveEffectiveFaceHideMode,
  type FaceHidePlan,
} from './faceHideProcessor';

describe('computeFaceHidePlan', () => {
  it('returns none when no faces are detected or dimensions are invalid', () => {
    expect(computeFaceHidePlan(1000, 1500, [])).toEqual({
      faces: [],
      recommendedMode: 'none',
      cropTopY: 0,
      canCropHead: false,
    });
    expect(
      computeFaceHidePlan(0, 1000, [{ x: 10, y: 10, width: 50, height: 50 }]),
    ).toEqual({
      faces: [],
      recommendedMode: 'none',
      cropTopY: 0,
      canCropHead: false,
    });
    expect(
      computeFaceHidePlan(1000, -10, [{ x: 10, y: 10, width: 50, height: 50 }]),
    ).toEqual({
      faces: [],
      recommendedMode: 'none',
      cropTopY: 0,
      canCropHead: false,
    });
  });

  it('recommends crop_head for an upper-half face on a full-body fashion photo', () => {
    const plan = computeFaceHidePlan(1000, 1500, [
      { x: 420, y: 120, width: 160, height: 180 },
    ]);
    // maxBottom = 300 (20% of 1500), 300 + 180 * 0.08 = 314.4 -> 314
    expect(plan.canCropHead).toBe(true);
    expect(plan.recommendedMode).toBe('crop_head');
    expect(plan.cropTopY).toBe(314);
    expect(1500 - plan.cropTopY).toBeGreaterThanOrEqual(1500 * 0.5);
    expect(plan.faces).toEqual([{ x: 420, y: 120, width: 160, height: 180 }]);
  });

  it('recommends blur_face when a large close-up face extends past 48% height', () => {
    const plan = computeFaceHidePlan(1000, 1000, [
      { x: 250, y: 180, width: 500, height: 480 },
    ]);
    expect(plan.canCropHead).toBe(false);
    expect(plan.recommendedMode).toBe('blur_face');
  });

  it('recommends blur_face when any of multiple faces extends lower than 48% height', () => {
    const plan = computeFaceHidePlan(1000, 1000, [
      { x: 120, y: 80, width: 120, height: 130 }, // bottom = 210 (<= 480)
      { x: 560, y: 390, width: 140, height: 150 }, // bottom = 540 (> 480)
    ]);
    expect(plan.canCropHead).toBe(false);
    expect(plan.recommendedMode).toBe('blur_face');
    expect(plan.faces).toHaveLength(2);
  });

  it('clamps out-of-bounds boxes safely and ignores degenerate boxes', () => {
    const plan = computeFaceHidePlan(800, 1000, [
      { x: -40, y: -20, width: 200, height: 220 },
      { x: 900, y: 100, width: 50, height: 50 }, // completely outside
    ]);
    expect(plan.faces).toEqual([{ x: 0, y: 0, width: 160, height: 200 }]);
    expect(plan.canCropHead).toBe(true);
    expect(plan.recommendedMode).toBe('crop_head');
    // maxBottom = 200, maxFaceH = 200 -> 200 + 16 = 216
    expect(plan.cropTopY).toBe(216);
  });

  it('clamps cropTopY to 48% when face is near boundary and still leaves >= 50% height', () => {
    const plan = computeFaceHidePlan(1000, 1000, [
      { x: 400, y: 270, width: 200, height: 205 }, // bottom = 475 <= 480
    ]);
    // 475 + 205 * 0.08 = 491.4 -> clamped to 480 (520px remaining >= 500px)
    expect(plan.canCropHead).toBe(true);
    expect(plan.recommendedMode).toBe('crop_head');
    expect(plan.cropTopY).toBe(480);
  });
});

describe('deriveAutoFaceHideMode', () => {
  const cropSafePlan: FaceHidePlan = {
    faces: [{ x: 400, y: 100, width: 160, height: 180 }],
    recommendedMode: 'crop_head',
    cropTopY: 294,
    canCropHead: true,
  };
  const blurOnlyPlan: FaceHidePlan = {
    faces: [{ x: 250, y: 180, width: 500, height: 480 }],
    recommendedMode: 'blur_face',
    cropTopY: 480,
    canCropHead: false,
  };
  const noFacePlan: FaceHidePlan = {
    faces: [],
    recommendedMode: 'none',
    cropTopY: 0,
    canCropHead: false,
  };

  it('returns none when plan is missing or has no faces', () => {
    expect(deriveAutoFaceHideMode(undefined, [{ visualSource: 'saved', imageUrl: 'https://cdn/a.jpg' }])).toBe('none');
    expect(deriveAutoFaceHideMode(noFacePlan, [{ visualSource: 'saved', imageUrl: 'https://cdn/a.jpg' }])).toBe('none');
  });

  it('returns original when cast is empty, ai-only, offscreen, or image-less', () => {
    expect(deriveAutoFaceHideMode(cropSafePlan, [])).toBe('original');
    expect(deriveAutoFaceHideMode(cropSafePlan, [{ visualSource: 'ai' }])).toBe('original');
    expect(deriveAutoFaceHideMode(cropSafePlan, [{ visualSource: 'offscreen', imageUrl: 'https://cdn/a.jpg' }])).toBe('original');
    expect(deriveAutoFaceHideMode(cropSafePlan, [{ visualSource: 'saved', imageUrl: '   ' }])).toBe('original');
    expect(deriveAutoFaceHideMode(cropSafePlan, [{ visualSource: 'upload', imageUrl: null }])).toBe('original');
  });

  it('handles face + hair traits with crop_head when safe and blur_face when unsafe', () => {
    expect(
      deriveAutoFaceHideMode(cropSafePlan, [
        { visualSource: 'saved', imageUrl: 'https://cdn/a.jpg', referenceTraits: ['face', 'hair', 'body'] },
      ]),
    ).toBe('crop_head');
    expect(
      deriveAutoFaceHideMode(blurOnlyPlan, [
        { visualSource: 'saved', imageUrl: 'https://cdn/a.jpg', referenceTraits: ['face', 'hair', 'body'] },
      ]),
    ).toBe('blur_face');
    expect(
      deriveAutoFaceHideMode(cropSafePlan, [
        { visualSource: 'upload', imageUrl: 'https://cdn/u.jpg', referenceTraits: ['face', 'hair'] },
      ]),
    ).toBe('crop_head');
  });

  it('returns blur_face (never crop_head) when face is selected without hair', () => {
    expect(
      deriveAutoFaceHideMode(cropSafePlan, [
        { visualSource: 'saved', imageUrl: 'https://cdn/a.jpg', referenceTraits: ['face'] },
      ]),
    ).toBe('blur_face');
    expect(
      deriveAutoFaceHideMode(cropSafePlan, [
        { visualSource: 'upload', imageUrl: 'https://cdn/a.jpg', referenceTraits: ['face', 'body'] },
      ]),
    ).toBe('blur_face');
  });

  it('returns original when no image-backed cast member uses face', () => {
    expect(
      deriveAutoFaceHideMode(cropSafePlan, [
        { visualSource: 'saved', imageUrl: 'https://cdn/a.jpg', referenceTraits: ['body'] },
      ]),
    ).toBe('original');
    expect(
      deriveAutoFaceHideMode(cropSafePlan, [
        { visualSource: 'upload', imageUrl: 'https://cdn/a.jpg', referenceTraits: ['hair'] },
      ]),
    ).toBe('original');
  });

  it('unions traits across multiple image-backed cast members', () => {
    expect(
      deriveAutoFaceHideMode(cropSafePlan, [
        { visualSource: 'saved', imageUrl: 'https://cdn/a.jpg', referenceTraits: ['face'] },
        { visualSource: 'upload', imageUrl: 'https://cdn/b.jpg', referenceTraits: ['hair'] },
      ]),
    ).toBe('crop_head');
    expect(
      deriveAutoFaceHideMode(blurOnlyPlan, [
        { visualSource: 'saved', imageUrl: 'https://cdn/a.jpg', referenceTraits: ['face'] },
        { visualSource: 'upload', imageUrl: 'https://cdn/b.jpg', referenceTraits: ['hair'] },
      ]),
    ).toBe('blur_face');
  });

  it('defaults undefined referenceTraits to [face, hair, body]', () => {
    expect(
      deriveAutoFaceHideMode(cropSafePlan, [
        { visualSource: 'saved', imageUrl: 'https://cdn/a.jpg' },
      ]),
    ).toBe('crop_head');
    expect(
      deriveAutoFaceHideMode(blurOnlyPlan, [
        { visualSource: 'upload', imageUrl: 'https://cdn/a.jpg' },
      ]),
    ).toBe('blur_face');
  });
});

describe('resolveEffectiveFaceHideMode', () => {
  const url = 'https://cdn/product-1.jpg';
  const cropSafePlan: FaceHidePlan = {
    faces: [{ x: 400, y: 100, width: 160, height: 180 }],
    recommendedMode: 'crop_head',
    cropTopY: 294,
    canCropHead: true,
  };
  const blurOnlyPlan: FaceHidePlan = {
    faces: [{ x: 250, y: 180, width: 500, height: 480 }],
    recommendedMode: 'blur_face',
    cropTopY: 480,
    canCropHead: false,
  };
  const savedFaceCast = [
    { visualSource: 'saved' as const, imageUrl: 'https://cdn/char.jpg', referenceTraits: ['face', 'hair', 'body'] as const },
  ].map((m) => ({ ...m, referenceTraits: [...m.referenceTraits] }));

  it('returns none when image has no detected faces', () => {
    expect(resolveEffectiveFaceHideMode(url, {}, savedFaceCast, { [url]: 'blur_face' })).toBe('none');
  });

  it('ignores stale overrides when no image-backed cast exists', () => {
    expect(
      resolveEffectiveFaceHideMode(url, { [url]: cropSafePlan }, [{ visualSource: 'ai' }], { [url]: 'crop_head' }),
    ).toBe('original');
    expect(
      resolveEffectiveFaceHideMode(url, { [url]: cropSafePlan }, [], { [url]: 'blur_face' }),
    ).toBe('original');
  });

  it('honors explicit original, blur_face, and crop_head overrides when image-backed cast exists', () => {
    expect(resolveEffectiveFaceHideMode(url, { [url]: cropSafePlan }, savedFaceCast, { [url]: 'original' })).toBe('original');
    expect(resolveEffectiveFaceHideMode(url, { [url]: cropSafePlan }, savedFaceCast, { [url]: 'blur_face' })).toBe('blur_face');
    expect(resolveEffectiveFaceHideMode(url, { [url]: cropSafePlan }, savedFaceCast, { [url]: 'crop_head' })).toBe('crop_head');
  });

  it('downgrades crop_head override to blur_face when plan.canCropHead is false', () => {
    expect(resolveEffectiveFaceHideMode(url, { [url]: blurOnlyPlan }, savedFaceCast, { [url]: 'crop_head' })).toBe('blur_face');
  });

  it('falls back to deriveAutoFaceHideMode when no override is set', () => {
    expect(
      resolveEffectiveFaceHideMode(
        url,
        { [url]: cropSafePlan },
        [{ visualSource: 'saved', imageUrl: 'https://cdn/char.jpg', referenceTraits: ['face', 'body'] }],
        {},
      ),
    ).toBe('blur_face');
  });
});
