import { validateProductUrl } from '../../core/utils/validators';
import { shopeeImageUrl } from './shopeeImage';

export const MIN_PRODUCT_IMAGES = 1;
export const MAX_PRODUCT_IMAGES = 10;
export const MAX_REFERENCE_VIDEOS = 3;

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
