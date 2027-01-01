export const SHOPEE_IMAGE_BASE_URL = 'https://cf.shopee.co.th/file/';

/// Extracts the base image hash from a Shopee image URL or hash.
/// Examples:
///   https://down-th.img.susercontent.com/file/th-abc@resize_w1080_nl.webp
///   https://down-th.img.susercontent.com/file/th-abc.webp
///   th-abc
/// all become `th-abc`.
export function shopeeImageHash(value: string): string {
  const withoutQuery = value.split(/[?#]/)[0];
  const marker = '/file/';
  const index = withoutQuery.lastIndexOf(marker);
  const afterFile =
    index >= 0 ? withoutQuery.slice(index + marker.length) : withoutQuery;
  return afterFile.replace(/@.*$/, '').replace(/\.webp$/i, '');
}

/// Builds the App-facing Shopee image URL from a hash or any Shopee image URL.
/// `resize` is the suffix after `@resize_`, e.g. `w238_nl` or `w1080_nl`.
export function shopeeImageUrl(hashOrUrl: string, resize?: string): string {
  const hash = shopeeImageHash(hashOrUrl);
  const suffix = resize ? `@resize_${resize}` : '';
  return `${SHOPEE_IMAGE_BASE_URL}${hash}${suffix}.webp`;
}
