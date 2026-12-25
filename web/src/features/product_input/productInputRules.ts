import { validateProductUrl } from '../../core/utils/validators';
import { shopeeImageUrl } from './shopeeImage';

export const MIN_PRODUCT_IMAGES = 1;
export const MAX_PRODUCT_IMAGES = 49;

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

export type CharacterMode = 'ai' | 'upload' | 'saved';

export interface ProductInputSubmission {
  hasProduct: boolean;
  selectedImageCount: number;
  characterMode: CharacterMode;
  faceConsent: boolean;
  hasCharacterImage: boolean;
}

/** Returns a Thai error message, or null when the submission is valid. */
export function validateProductInputSubmission(
  input: ProductInputSubmission,
): string | null {
  if (!input.hasProduct) {
    return 'ยังไม่พบสินค้าจาก Shopee กรุณาเปิดหน้าสินค้าแล้วสลับกลับมาที่แอป';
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
  return null;
}
