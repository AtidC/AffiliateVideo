import type {
  CharacterReferenceTrait,
  VisualSource,
} from '../prompt_studio/videoPromptPlan';
import { resolveGalleryImageSrc } from './createProjectRules';

export type FaceHideMode = 'none' | 'crop_head' | 'blur_face' | 'original';

export interface FaceHideCastRef {
  visualSource: VisualSource;
  imageUrl?: string | null;
  referenceTraits?: CharacterReferenceTrait[];
}

const DEFAULT_FACE_HIDE_TRAITS: readonly CharacterReferenceTrait[] = [
  'face',
  'hair',
  'body',
];

function getImageBackedCast(cast: FaceHideCastRef[]): FaceHideCastRef[] {
  return cast.filter(
    (member) =>
      (member.visualSource === 'saved' || member.visualSource === 'upload') &&
      Boolean(member.imageUrl?.trim()),
  );
}

/**
 * Derives the automatic face-hide mode from detected faces and active cast
 * reference traits. Returns 'original' when no on-screen image-backed cast
 * exists or when no image-backed cast member requests 'face'.
 */
export function deriveAutoFaceHideMode(
  plan: FaceHidePlan | undefined,
  cast: FaceHideCastRef[],
): FaceHideMode {
  if (!plan || plan.faces.length === 0) return 'none';
  const imageBacked = getImageBackedCast(cast);
  if (imageBacked.length === 0) return 'original';

  let usesFace = false;
  let usesHair = false;
  for (const member of imageBacked) {
    const traits =
      member.referenceTraits === undefined
        ? DEFAULT_FACE_HIDE_TRAITS
        : member.referenceTraits;
    for (const trait of traits) {
      if (trait === 'face') usesFace = true;
      else if (trait === 'hair') usesHair = true;
    }
  }

  if (!usesFace) return 'original';
  if (usesHair) return plan.canCropHead ? 'crop_head' : 'blur_face';
  return 'blur_face';
}

/**
 * Resolves the effective face-hide mode for an image URL, respecting explicit
 * overrides only while an on-screen image-backed cast member is active and
 * downgrading crop_head -> blur_face when cropping is unsafe.
 */
export function resolveEffectiveFaceHideMode(
  url: string,
  plans: Record<string, FaceHidePlan>,
  cast: FaceHideCastRef[],
  overrides: Record<string, FaceHideMode>,
): FaceHideMode {
  const plan = plans[url];
  if (!plan || plan.faces.length === 0) return 'none';
  if (getImageBackedCast(cast).length === 0) return 'original';

  const override = overrides[url];
  if (override) {
    if (override === 'crop_head' && !plan.canCropHead) return 'blur_face';
    return override;
  }
  return deriveAutoFaceHideMode(plan, cast);
}

export interface DetectedFaceBox {
  x: number; // pixel space
  y: number;
  width: number;
  height: number;
}

export interface FaceHidePlan {
  faces: DetectedFaceBox[];
  recommendedMode: 'none' | 'crop_head' | 'blur_face';
  cropTopY: number; // used when mode === 'crop_head'
  canCropHead: boolean;
}

const EMPTY_FACE_HIDE_PLAN: FaceHidePlan = {
  faces: [],
  recommendedMode: 'none',
  cropTopY: 0,
  canCropHead: false,
};

const MEDIAPIPE_WASM_URL =
  'https://cdn.jsdelivr.net/npm/@mediapipe/tasks-vision/wasm';
const BLAZE_FACE_FULL_RANGE_MODEL_URL =
  'https://storage.googleapis.com/mediapipe-models/face_detector/blaze_face_full_range/float16/1/blaze_face_full_range.tflite';
const MIN_DETECTION_CONFIDENCE = 0.45;
const MAX_OUTPUT_DIMENSION = 1280;
const JPEG_QUALITY = 0.85;

interface FaceDetectorLike {
  detect(image: HTMLImageElement): {
    detections?: Array<{
      boundingBox?: {
        originX: number;
        originY: number;
        width: number;
        height: number;
      };
    }>;
  };
}

let detectorPromise: Promise<FaceDetectorLike | null> | null = null;
const detectionCache = new Map<string, Promise<FaceHidePlan>>();

function clampFaceBox(
  box: DetectedFaceBox,
  imgWidth: number,
  imgHeight: number,
): DetectedFaceBox | null {
  if (
    !Number.isFinite(box.x) ||
    !Number.isFinite(box.y) ||
    !Number.isFinite(box.width) ||
    !Number.isFinite(box.height)
  ) {
    return null;
  }
  const x0 = Math.max(0, Math.min(imgWidth, box.x));
  const y0 = Math.max(0, Math.min(imgHeight, box.y));
  const x1 = Math.max(0, Math.min(imgWidth, box.x + box.width));
  const y1 = Math.max(0, Math.min(imgHeight, box.y + box.height));
  const width = x1 - x0;
  const height = y1 - y0;
  if (width <= 0 || height <= 0) return null;
  return { x: x0, y: y0, width, height };
}

/**
 * Pure planner that decides whether detected faces should be cropped out
 * (removing both face and hair when all faces are in the upper half and
 * at least 50% of the image height remains) or covered with a soft blur.
 */
export function computeFaceHidePlan(
  imgWidth: number,
  imgHeight: number,
  faces: DetectedFaceBox[],
): FaceHidePlan {
  if (
    !Number.isFinite(imgWidth) ||
    !Number.isFinite(imgHeight) ||
    imgWidth <= 0 ||
    imgHeight <= 0 ||
    faces.length === 0
  ) {
    return EMPTY_FACE_HIDE_PLAN;
  }

  const clampedFaces: DetectedFaceBox[] = [];
  for (const face of faces) {
    const clamped = clampFaceBox(face, imgWidth, imgHeight);
    if (clamped) clampedFaces.push(clamped);
  }
  if (clampedFaces.length === 0) {
    return EMPTY_FACE_HIDE_PLAN;
  }

  let maxBottom = 0;
  let maxFaceH = 0;
  for (const face of clampedFaces) {
    const bottom = face.y + face.height;
    if (bottom > maxBottom) maxBottom = bottom;
    if (face.height > maxFaceH) maxFaceH = face.height;
  }

  const cropTopY = Math.max(
    0,
    Math.min(
      Math.round(imgHeight * 0.48),
      Math.round(maxBottom + maxFaceH * 0.08),
    ),
  );
  const canCropHead =
    maxBottom <= imgHeight * 0.48 && imgHeight - cropTopY >= imgHeight * 0.5;
  const recommendedMode = canCropHead ? 'crop_head' : 'blur_face';

  return {
    faces: clampedFaces,
    recommendedMode,
    cropTopY,
    canCropHead,
  };
}

async function loadFaceDetector(): Promise<FaceDetectorLike | null> {
  if (!detectorPromise) {
    detectorPromise = (async () => {
      try {
        const vision = await import('@mediapipe/tasks-vision');
        const fileset =
          await vision.FilesetResolver.forVisionTasks(MEDIAPIPE_WASM_URL);
        const createWithDelegate = async (delegate: 'GPU' | 'CPU') =>
          vision.FaceDetector.createFromOptions(fileset, {
            baseOptions: {
              modelAssetPath: BLAZE_FACE_FULL_RANGE_MODEL_URL,
              delegate,
            },
            runningMode: 'IMAGE',
            minDetectionConfidence: MIN_DETECTION_CONFIDENCE,
          });
        try {
          return await createWithDelegate('GPU');
        } catch {
          return await createWithDelegate('CPU');
        }
      } catch {
        detectorPromise = null;
        return null;
      }
    })();
  }
  return detectorPromise;
}

function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    if (!/^(?:blob|data):/i.test(src)) {
      img.crossOrigin = 'anonymous';
    }
    img.decoding = 'async';
    img.onload = () => {
      if (img.naturalWidth > 0 && img.naturalHeight > 0) {
        resolve(img);
      } else {
        reject(new Error('Invalid image dimensions'));
      }
    };
    img.onerror = () => reject(new Error('Failed to load image'));
    img.src = src;
  });
}

/**
 * Lazily detects human faces in a product reference image URL client-side.
 * Never throws: returns an empty plan on any load, CORS, or WASM failure.
 */
export function detectFacesInImageUrl(url: string): Promise<FaceHidePlan> {
  const src = resolveGalleryImageSrc(url);
  if (!src) return Promise.resolve(EMPTY_FACE_HIDE_PLAN);

  const cached = detectionCache.get(src);
  if (cached) return cached;

  const task = (async (): Promise<FaceHidePlan> => {
    try {
      const [img, detector] = await Promise.all([
        loadImage(src),
        loadFaceDetector(),
      ]);
      if (!detector) return EMPTY_FACE_HIDE_PLAN;
      const result = detector.detect(img);
      const boxes: DetectedFaceBox[] = [];
      for (const detection of result.detections ?? []) {
        const bb = detection.boundingBox;
        if (!bb) continue;
        boxes.push({
          x: bb.originX,
          y: bb.originY,
          width: bb.width,
          height: bb.height,
        });
      }
      return computeFaceHidePlan(img.naturalWidth, img.naturalHeight, boxes);
    } catch {
      return EMPTY_FACE_HIDE_PLAN;
    }
  })();

  detectionCache.set(src, task);
  return task;
}

function fitWithinMaxDimension(
  width: number,
  height: number,
  maxDim: number,
): { width: number; height: number } {
  const longest = Math.max(width, height);
  if (longest <= maxDim) {
    return { width: Math.max(1, Math.round(width)), height: Math.max(1, Math.round(height)) };
  }
  const scale = maxDim / longest;
  return {
    width: Math.max(1, Math.round(width * scale)),
    height: Math.max(1, Math.round(height * scale)),
  };
}

function createCanvas(width: number, height: number): HTMLCanvasElement {
  const canvas = document.createElement('canvas');
  canvas.width = Math.max(1, Math.round(width));
  canvas.height = Math.max(1, Math.round(height));
  return canvas;
}

/**
 * Multi-pass downscale -> upscale blur using offscreen canvases so results stay
 * consistent across browsers (including Safari) with no dark edge bleeding.
 */
function buildBlurredPatchCanvas(
  source: HTMLImageElement,
  sx: number,
  sy: number,
  sw: number,
  sh: number,
  dw: number,
  dh: number,
): HTMLCanvasElement {
  const targetW = Math.max(1, Math.round(dw));
  const targetH = Math.max(1, Math.round(dh));
  const tinyW = Math.max(4, Math.min(12, Math.round(targetW / 18)));
  const tinyH = Math.max(4, Math.min(12, Math.round(targetH / 18)));
  const midW = Math.max(tinyW, Math.round(targetW / 4));
  const midH = Math.max(tinyH, Math.round(targetH / 4));

  const pass1 = createCanvas(midW, midH);
  const p1Ctx = pass1.getContext('2d');
  if (p1Ctx) {
    p1Ctx.imageSmoothingEnabled = true;
    p1Ctx.imageSmoothingQuality = 'high';
    p1Ctx.drawImage(source, sx, sy, sw, sh, 0, 0, midW, midH);
  }

  const tiny = createCanvas(tinyW, tinyH);
  const tinyCtx = tiny.getContext('2d');
  if (tinyCtx) {
    tinyCtx.imageSmoothingEnabled = true;
    tinyCtx.imageSmoothingQuality = 'high';
    tinyCtx.drawImage(pass1, 0, 0, tinyW, tinyH);
  }

  const upMid = createCanvas(midW, midH);
  const upMidCtx = upMid.getContext('2d');
  if (upMidCtx) {
    upMidCtx.imageSmoothingEnabled = true;
    upMidCtx.imageSmoothingQuality = 'high';
    upMidCtx.drawImage(tiny, 0, 0, midW, midH);
  }

  const out = createCanvas(targetW, targetH);
  const outCtx = out.getContext('2d');
  if (outCtx) {
    outCtx.imageSmoothingEnabled = true;
    outCtx.imageSmoothingQuality = 'high';
    outCtx.drawImage(upMid, 0, 0, targetW, targetH);
  }
  return out;
}

function canvasToJpegBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob(
      (blob) => {
        if (blob) resolve(blob);
        else reject(new Error('Failed to encode processed image'));
      },
      'image/jpeg',
      JPEG_QUALITY,
    );
  });
}

/**
 * Renders either a head-cropped image or a multi-pass elliptical face-blurred
 * image into a JPEG Blob (capped at 1280px max dimension).
 */
export async function renderFaceHiddenBlob(
  url: string,
  plan: FaceHidePlan,
  mode: 'crop_head' | 'blur_face',
): Promise<Blob> {
  const src = resolveGalleryImageSrc(url);
  const img = await loadImage(src);

  if (mode === 'crop_head') {
    const cropY = Math.max(0, Math.min(plan.cropTopY, img.naturalHeight - 1));
    const cropH = img.naturalHeight - cropY;
    const dst = fitWithinMaxDimension(img.naturalWidth, cropH, MAX_OUTPUT_DIMENSION);
    const canvas = createCanvas(dst.width, dst.height);
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('Canvas 2D context unavailable');
    ctx.drawImage(
      img,
      0,
      cropY,
      img.naturalWidth,
      cropH,
      0,
      0,
      dst.width,
      dst.height,
    );
    return canvasToJpegBlob(canvas);
  }

  const dst = fitWithinMaxDimension(
    img.naturalWidth,
    img.naturalHeight,
    MAX_OUTPUT_DIMENSION,
  );
  const canvas = createCanvas(dst.width, dst.height);
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('Canvas 2D context unavailable');

  ctx.drawImage(img, 0, 0, dst.width, dst.height);

  const scaleX = dst.width / img.naturalWidth;
  const scaleY = dst.height / img.naturalHeight;

  for (const face of plan.faces) {
    const padX = face.width * 0.25;
    const padY = face.height * 0.3;

    const sx0 = Math.max(0, face.x - padX);
    const sy0 = Math.max(0, face.y - padY);
    const sx1 = Math.min(img.naturalWidth, face.x + face.width + padX);
    const sy1 = Math.min(img.naturalHeight, face.y + face.height + padY);
    const sw = sx1 - sx0;
    const sh = sy1 - sy0;
    if (sw <= 1 || sh <= 1) continue;

    const dx = sx0 * scaleX;
    const dy = sy0 * scaleY;
    const dw = sw * scaleX;
    const dh = sh * scaleY;

    const blurredPatch = buildBlurredPatchCanvas(img, sx0, sy0, sw, sh, dw, dh);
    const cx = (face.x + face.width / 2) * scaleX;
    const cy = (face.y + face.height / 2) * scaleY;
    const radX = Math.max(1, (face.width / 2 + padX) * scaleX);
    const radY = Math.max(1, (face.height / 2 + padY) * scaleY);

    ctx.save();
    ctx.beginPath();
    ctx.ellipse(cx, cy, radX, radY, 0, 0, Math.PI * 2);
    ctx.clip();
    ctx.drawImage(blurredPatch, dx, dy, dw, dh);
    ctx.restore();
  }

  return canvasToJpegBlob(canvas);
}
