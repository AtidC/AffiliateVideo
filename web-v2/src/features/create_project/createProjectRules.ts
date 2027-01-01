import { validateProductUrl } from '../../core/utils/validators';
import type {
  BGMMode,
  CharacterReferenceTrait,
  VisualSource,
  VoiceSource,
} from '../prompt_studio/videoPromptPlan';
import { getPresetCastDefaults } from './briefPresets';
import { shopeeImageUrl } from './shopeeImage';

export const MIN_PRODUCT_IMAGES = 1;
export const MAX_PRODUCT_IMAGES = 10;
export const MAX_REFERENCE_VIDEOS = 3;
export const MAX_CAST_MEMBERS = 5;
export const DEFAULT_CHARACTER_REFERENCE_TRAITS: CharacterReferenceTrait[] = [
  'face',
  'hair',
  'body',
];

export const VOICE_SOURCE_LABELS: Record<VoiceSource, string> = {
  ai: 'เสียง AI',
  voice_reference: 'ยืมเนื้อเสียง',
  vocal_track: 'เสียงพูดตรง ๆ',
};

export const BGM_MODE_LABELS: Record<BGMMode, string> = {
  ai: 'ให้ AI จัดให้',
  none: 'ไม่มีเพลง',
  bgm_reference: 'อัปโหลดเพลงเอง',
};

export interface DraftCastMember {
  id: string;
  name: string;
  visualSource: VisualSource;
  characterId: string | null;
  imageUrl: string | null;
  imageFileName: string;
  visualTraits: string;
  referenceTraits: CharacterReferenceTrait[];
  faceConsent: boolean;
  voiceSource: VoiceSource;
  voiceTraits: string;
  audioUrl: string | null;
  audioFileName: string;
  hasNewAudioFile: boolean;
  voiceConsent: boolean;
}

export interface DraftNarratorAudio {
  enabled: boolean;
  source: VoiceSource;
  voiceTraits: string;
  audioUrl: string | null;
  audioFileName: string;
  hasNewAudioFile: boolean;
  voiceConsent: boolean;
}

export interface DraftBGMAudio {
  mode: BGMMode;
  prompt: string;
  audioUrl: string | null;
  audioFileName: string;
  hasNewAudioFile: boolean;
  voiceConsent: boolean;
}

export interface DraftClipAudio {
  noSpeech: boolean;
  narrator: DraftNarratorAudio;
  bgm: DraftBGMAudio;
}

export function createDefaultCastMember(
  overrides?: Partial<DraftCastMember>,
): DraftCastMember {
  return {
    id: overrides?.id ?? `cast-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    name: overrides?.name ?? 'ตัวละครหลัก',
    visualSource: overrides?.visualSource ?? 'ai',
    characterId: overrides?.characterId ?? null,
    imageUrl: overrides?.imageUrl ?? null,
    imageFileName: overrides?.imageFileName ?? '',
    visualTraits: overrides?.visualTraits ?? '',
    referenceTraits: overrides?.referenceTraits
      ? [...overrides.referenceTraits]
      : [...DEFAULT_CHARACTER_REFERENCE_TRAITS],
    faceConsent: overrides?.faceConsent ?? false,
    voiceSource: overrides?.voiceSource ?? 'ai',
    voiceTraits: overrides?.voiceTraits ?? '',
    audioUrl: overrides?.audioUrl ?? null,
    audioFileName: overrides?.audioFileName ?? '',
    hasNewAudioFile: overrides?.hasNewAudioFile ?? false,
    voiceConsent: overrides?.voiceConsent ?? false,
  };
}

/** True when at least one cast member uses a saved or uploaded image. */
export function hasImageBackedCast(cast: DraftCastMember[]): boolean {
  return cast.some(
    (member) =>
      (member.visualSource === 'saved' || member.visualSource === 'upload') &&
      Boolean(member.imageUrl?.trim()),
  );
}

export function createDefaultClipAudio(
  overrides?: Partial<{ noSpeech: boolean; narrator: Partial<DraftNarratorAudio>; bgm: Partial<DraftBGMAudio> }>,
): DraftClipAudio {
  return {
    noSpeech: overrides?.noSpeech ?? false,
    narrator: {
      enabled: overrides?.narrator?.enabled ?? false,
      source: overrides?.narrator?.source ?? 'ai',
      voiceTraits: overrides?.narrator?.voiceTraits ?? '',
      audioUrl: overrides?.narrator?.audioUrl ?? null,
      audioFileName: overrides?.narrator?.audioFileName ?? '',
      hasNewAudioFile: overrides?.narrator?.hasNewAudioFile ?? false,
      voiceConsent: overrides?.narrator?.voiceConsent ?? false,
    },
    bgm: {
      mode: overrides?.bgm?.mode ?? 'ai',
      prompt: overrides?.bgm?.prompt ?? '',
      audioUrl: overrides?.bgm?.audioUrl ?? null,
      audioFileName: overrides?.bgm?.audioFileName ?? '',
      hasNewAudioFile: overrides?.bgm?.hasNewAudioFile ?? false,
      voiceConsent: overrides?.bgm?.voiceConsent ?? false,
    },
  };
}

export function createPresetCastState(presetId: string): {
  cast: DraftCastMember[];
  clipAudio: DraftClipAudio;
} {
  const defaults = getPresetCastDefaults(presetId);
  return {
    cast: defaults.cast.map((c, idx) =>
      createDefaultCastMember({
        id: `cast-preset-${presetId}-${idx + 1}`,
        name: c.name,
        visualSource: c.visualSource,
        voiceSource: 'ai',
      }),
    ),
    clipAudio: createDefaultClipAudio({
      noSpeech: defaults.noSpeech,
      narrator: { enabled: defaults.narratorEnabled, source: 'ai' },
      bgm: { mode: defaults.bgmMode },
    }),
  };
}

/** Validates v2.4 cast[] + clipAudio before upload/submit. Returns Thai error or null. */
export function validateCastAndClipAudioSubmission(
  cast: DraftCastMember[],
  clipAudio: DraftClipAudio,
): string | null {
  if (cast.length > MAX_CAST_MEMBERS) {
    return `เพิ่มตัวละครได้สูงสุด ${MAX_CAST_MEMBERS} คน`;
  }
  for (let i = 0; i < cast.length; i++) {
    const member = cast[i];
    const label = member.name.trim() || `ตัวละครที่ ${i + 1}`;
    if (member.visualSource === 'upload') {
      if (!member.imageUrl) {
        return `${label}: กรุณาเลือกรูปใบหน้าก่อนดำเนินการ`;
      }
      if (!member.faceConsent) {
        return `${label}: กรุณายืนยันสิทธิ์การใช้รูปใบหน้าก่อนดำเนินการ`;
      }
    }
    if (member.visualSource === 'saved' && !member.imageUrl) {
      return `${label}: กรุณาเลือกตัวละครที่บันทึกไว้ก่อนดำเนินการ`;
    }
    if (
      (member.visualSource === 'saved' || member.visualSource === 'upload') &&
      member.imageUrl &&
      member.referenceTraits.length === 0
    ) {
      return 'กรุณาเลือกอย่างน้อย 1 ส่วนที่ต้องการใช้จากรูปตัวละคร (ใบหน้า / ทรงผม / รูปร่าง)';
    }
    if (member.visualSource === 'ai' && member.visualTraits.trim().length > 300) {
      return 'คำอธิบายลักษณะตัวละครต้องไม่เกิน 300 ตัวอักษร';
    }
    if (!clipAudio.noSpeech && member.voiceSource !== 'ai') {
      if (!member.audioUrl) {
        return `${label}: กรุณาเลือกไฟล์เสียงหรือเปลี่ยนกลับเป็นให้ AI สร้างเสียง`;
      }
      if (member.hasNewAudioFile && !member.voiceConsent) {
        return `${label}: กรุณายืนยันสิทธิ์การใช้ไฟล์เสียงก่อนดำเนินการ`;
      }
    }
  }
  if (!clipAudio.noSpeech && clipAudio.narrator.enabled && clipAudio.narrator.source !== 'ai') {
    if (!clipAudio.narrator.audioUrl) {
      return 'เสียงผู้บรรยาย: กรุณาเลือกไฟล์เสียงหรือเปลี่ยนเป็นให้ AI สร้างเสียง';
    }
    if (clipAudio.narrator.hasNewAudioFile && !clipAudio.narrator.voiceConsent) {
      return 'เสียงผู้บรรยาย: กรุณายืนยันสิทธิ์การใช้ไฟล์เสียงก่อนดำเนินการ';
    }
  }
  if (clipAudio.bgm.mode === 'bgm_reference') {
    if (!clipAudio.bgm.audioUrl) {
      return 'เพลงประกอบ: กรุณาเลือกไฟล์เพลงหรือเปลี่ยนโหมดเพลงประกอบ';
    }
    if (clipAudio.bgm.hasNewAudioFile && !clipAudio.bgm.voiceConsent) {
      return 'เพลงประกอบ: กรุณายืนยันสิทธิ์การใช้ไฟล์เพลงก่อนดำเนินการ';
    }
  }
  return null;
}

/**
 * Resolves the src for the fullscreen gallery. Local previews (`blob:`,
 * `data:`) and non-Shopee URLs (e.g. presigned uploads) are shown as-is;
 * Shopee hashes and Shopee `/file/` URLs are rebuilt through
 * `shopeeImageUrl` so the gallery always renders a clean image.
 */
export function resolveGalleryImageSrc(src: string): string {
  const value = src.trim();
  if (value.length === 0) return value;
  if (/^(?:blob|data):/i.test(value)) return value;
  if (/^https?:\/\//i.test(value)) {
    try {
      const uri = new URL(value);
      const host = uri.hostname.toLowerCase();
      const isShopeeHost = host === 'shopee.co.th' || host.endsWith('.shopee.co.th') || host.endsWith('.susercontent.com');
      if (!isShopeeHost || !uri.pathname.includes('/file/')) return value;
    } catch {
      return value;
    }
  }
  return shopeeImageUrl(value);
}

/** True while the user can still select more product reference images. */
export function canSelectMoreProductImages(selectedCount: number): boolean {
  return selectedCount < MAX_PRODUCT_IMAGES;
}

/** Snapshot URLs must be supported Shopee product URLs (https + TH domains). */
export function isSupportedShopeeSnapshotUrl(rawUrl: string): boolean {
  return validateProductUrl(rawUrl) === null;
}

// Matches emoji/pictographs, variation selectors, ZWJ, keycap, regional flags,
// or any Unicode letter outside Latin (A-Z / a-z) and Thai scripts.
const DISALLOWED_TITLE_CHAR_RE =
  /[\p{Extended_Pictographic}\uFE0E\uFE0F\u200D\u20E3]|(?:\p{Regional_Indicator})|(?![A-Za-z\p{Script=Thai}])\p{L}/gu;

const TITLE_SEPARATOR_RE = /[|｜【】「」『』《》〈〉[\]]/g;

/**
 * Strips emojis and non-Thai/non-English scripts from noisy Shopee product
 * titles so the Creative LLM does not drift into Japanese/Chinese/etc.
 */
export function sanitizeShopeeTitle(raw: string): string {
  return raw
    .replace(TITLE_SEPARATOR_RE, ' ')
    .replace(DISALLOWED_TITLE_CHAR_RE, ' ')
    .replace(/\s+/g, ' ')
    .trim();
}

/** True when a product title still contains emojis or foreign scripts. */
export function hasDisallowedTitleChars(title: string): boolean {
  DISALLOWED_TITLE_CHAR_RE.lastIndex = 0;
  return DISALLOWED_TITLE_CHAR_RE.test(title);
}

export type CharacterMode = 'ai' | 'upload' | 'saved' | 'none';

const MAX_CHARACTER_NAME_LENGTH = 60;
const GENERIC_FILENAME_RE =
  /^(?:(?:img|image|photo|pic|picture|portrait|avatar|file|blob|screenshot|capture|pxl|dsc|dcim|line[\s_]?album)[\s\d]*|\d+)$/i;

function pad2(value: number): string {
  return String(value).padStart(2, '0');
}

/**
 * Resolves a character display name for auto-saving an uploaded face image:
 * prefers explicit user input, then a meaningful filename, then a timestamped Thai default.
 */
export function resolveAutoCharacterName(
  customName: string,
  fileName?: string | null,
  now?: Date,
): string {
  const trimmed = customName.trim();
  if (trimmed.length > 0) {
    return trimmed.slice(0, MAX_CHARACTER_NAME_LENGTH);
  }
  if (fileName) {
    const cleaned = fileName
      .replace(/\.[^.]+$/, '')
      .replace(/[_-]+/g, ' ')
      .replace(/\s+/g, ' ')
      .trim();
    if (cleaned.length > 0 && !GENERIC_FILENAME_RE.test(cleaned)) {
      return cleaned.slice(0, MAX_CHARACTER_NAME_LENGTH);
    }
  }
  const ts = now ?? new Date();
  return `ตัวละครของฉัน ${pad2(ts.getDate())}/${pad2(ts.getMonth() + 1)} ${pad2(ts.getHours())}:${pad2(ts.getMinutes())}`;
}

export interface ProductInputSubmission {
  hasProduct: boolean;
  selectedImageCount: number;
  characterMode: CharacterMode;
  faceConsent: boolean;
  hasCharacterImage: boolean;
  productTitle?: string;
  hasNewVoiceFile?: boolean;
  voiceConsent?: boolean;
  videoReferences?: Array<{
    startSec: number;
    endSec: number;
    purpose: string;
    note?: string;
  }>;
}

/** Returns a Thai error message, or null when the submission is valid. */
export function validateProductInputSubmission(
  input: ProductInputSubmission,
): string | null {
  if (!input.hasProduct) {
    return 'ยังไม่พบสินค้าจาก Shopee กรุณาเปิดหน้าสินค้าแล้วสลับกลับมาที่แอป';
  }
  if (input.productTitle !== undefined) {
    const trimmedTitle = input.productTitle.trim();
    if (trimmedTitle.length === 0) {
      return 'กรุณาระบุชื่อสินค้า';
    }
    if (hasDisallowedTitleChars(trimmedTitle)) {
      return 'ชื่อสินค้ายังมี Emoji หรือภาษาอื่น กรุณาแก้ไขให้เหลือแค่ชื่อสินค้า (ไทย/อังกฤษ)';
    }
  }
  if (input.selectedImageCount < MIN_PRODUCT_IMAGES) {
    return 'กรุณาเลือกรูปสินค้าอย่างน้อย 1 รูป';
  }
  if (input.selectedImageCount > MAX_PRODUCT_IMAGES) {
    return `เลือกรูปสินค้าได้สูงสุด ${MAX_PRODUCT_IMAGES} รูป (กัน 1 ช่องสำหรับ Character Sheet)`;
  }
  if (input.characterMode === 'upload') {
    if (!input.hasCharacterImage) {
      return 'กรุณาเลือกรูปใบหน้าก่อนดำเนินการ';
    }
    if (!input.faceConsent) {
      return 'กรุณายืนยันสิทธิ์การใช้รูปภาพก่อนดำเนินการ';
    }
  }
  if (input.characterMode === 'saved' && !input.hasCharacterImage) {
    return 'กรุณาเลือกตัวละครที่บันทึกไว้ก่อนดำเนินการ';
  }
  if (input.hasNewVoiceFile && input.characterMode !== 'upload' && !input.voiceConsent) {
    return 'กรุณายืนยันสิทธิ์การใช้ไฟล์เสียงอ้างอิงก่อนดำเนินการ';
  }
  if (input.videoReferences && input.videoReferences.length > 0) {
    if (input.videoReferences.length > MAX_REFERENCE_VIDEOS) {
      return `แนบวิดีโออ้างอิงได้สูงสุด ${MAX_REFERENCE_VIDEOS} คลิป`;
    }
    for (let i = 0; i < input.videoReferences.length; i++) {
      const vr = input.videoReferences[i];
      if (!Number.isFinite(vr.startSec) || !Number.isFinite(vr.endSec) || vr.startSec < 0 || vr.endSec <= vr.startSec) {
        return `วิดีโออ้างอิง @Video${i + 1}: กรุณาระบุช่วง Timeline ให้ถูกต้อง (เวลาจบต้องมากกว่าเวลาเริ่ม)`;
      }
      if (vr.endSec - vr.startSec > 45) {
        return `วิดีโออ้างอิง @Video${i + 1}: ช่วง Timeline ต้องไม่เกิน 45 วินาที`;
      }
      if (!vr.purpose) {
        return `วิดีโออ้างอิง @Video${i + 1}: กรุณาเลือกจุดประสงค์การอ้างอิง`;
      }
      if (vr.purpose === 'other' && (!vr.note || vr.note.trim().length === 0)) {
        return `วิดีโออ้างอิง @Video${i + 1}: กรุณาระบุรายละเอียดสิ่งที่ต้องการอ้างอิง`;
      }
    }
  }
  return null;
}
