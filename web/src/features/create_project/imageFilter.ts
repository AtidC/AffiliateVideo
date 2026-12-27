import { shopeeImageHash } from './shopeeImage';
import type { ShopeeProduct } from './shopeeClientExtractor';

export const MIN_PRODUCT_IMAGE_SIZE = 400;

// Shopee rotates the contents of certain CDN assets daily: the hash's second
// dash-separated segment stays fixed (e.g. `11134258`) while the trailing
// segments change every day. Match on that segment instead of the full hash.
const EXCLUDED_HASH_SEGMENTS = new Set(['11134258']);

function isExcludedHash(hash: string): boolean {
  return EXCLUDED_HASH_SEGMENTS.has(hash.split('-')[1]);
}

const LOAD_TIMEOUT_MS = 10000;

interface ImageSize {
  width: number;
  height: number;
}

const sizeCache = new Map<string, Promise<ImageSize | null>>();

function loadImageSize(url: string): Promise<ImageSize | null> {
  const cached = sizeCache.get(url);
  if (cached) return cached;

  const promise = new Promise<ImageSize | null>((resolve) => {
    let settled = false;
    const image = new Image();
    const finish = (size: ImageSize | null) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timer);
      if (size === null) sizeCache.delete(url);
      resolve(size);
    };
    const timer = window.setTimeout(() => finish(null), LOAD_TIMEOUT_MS);
    image.decoding = 'async';
    image.onload = () =>
      finish({ width: image.naturalWidth, height: image.naturalHeight });
    image.onerror = () => finish(null);
    image.src = url;
  });
  sizeCache.set(url, promise);
  return promise;
}

async function isImageAtLeast(
  url: string,
  minSize: number,
): Promise<boolean> {
  const size = await loadImageSize(url);
  // Keep images whose dimensions cannot be determined (e.g. transient
  // network errors) instead of silently dropping valid product images.
  if (!size) return true;
  return size.width >= minSize && size.height >= minSize;
}

export async function filterProductImages(
  product: ShopeeProduct,
  minSize = MIN_PRODUCT_IMAGE_SIZE,
): Promise<ShopeeProduct> {
  if (product.images.length === 0) return product;

  const keep = await Promise.all(
    product.images.map((url) => isImageAtLeast(url, minSize)),
  );
  const images = product.images.filter(
    (url, index) => keep[index] && !isExcludedHash(shopeeImageHash(url)),
  );
  if (images.length === product.images.length) return product;

  const kept = new Set(images);
  return {
    ...product,
    images,
    media: product.media.filter((item) => kept.has(item.url)),
  };
}
