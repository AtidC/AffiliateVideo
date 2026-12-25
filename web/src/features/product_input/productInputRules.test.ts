import { describe, expect, it } from 'vitest';
import {
  MAX_PRODUCT_IMAGES,
  MIN_PRODUCT_IMAGES,
  canSelectMoreProductImages,
  isSupportedShopeeSnapshotUrl,
  resolveGalleryImageSrc,
  validateProductInputSubmission,
} from './productInputRules';

describe('product image quota', () => {
  it('exposes the documented limits', () => {
    expect(MIN_PRODUCT_IMAGES).toBe(1);
    expect(MAX_PRODUCT_IMAGES).toBe(49);
  });

  it('allows selecting below the quota and blocks at the quota', () => {
    expect(canSelectMoreProductImages(0)).toBe(true);
    expect(canSelectMoreProductImages(1)).toBe(true);
    expect(canSelectMoreProductImages(48)).toBe(true);
    expect(canSelectMoreProductImages(49)).toBe(false);
    expect(canSelectMoreProductImages(50)).toBe(false);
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

  it('rejects more than 49 selected images', () => {
    const message = validateProductInputSubmission({
      ...valid,
      selectedImageCount: 50,
    });
    expect(message).toContain('สูงสุด 49 รูป');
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
