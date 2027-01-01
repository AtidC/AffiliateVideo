/// Extracts Shopee product data (title, images, description) directly from
/// the client. All requests are anonymous - Shopee product pages are public.
///
/// Flow:
/// 1. GET the short link -> parse `{httpUrl:"..."}` to get shopid/itemid.
/// 2. GET the canonical /product/{shopid}/{itemid} page.
/// 3. Parse og:title / og:image / og:description + image hashes from srcSet.
import { shopeeImageHash, shopeeImageUrl } from './shopeeImage';

export interface ShopeeMedia {
  hash: string;
  url: string;
}

export interface ShopeeProduct {
  shopId: string;
  itemId: string;
  title: string;
  images: string[];
  media: ShopeeMedia[];
  videos?: string[];
  description?: string;
}

export class ShopeeExtractException extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'ShopeeExtractException';
  }
}

const httpUrlRe = /\{httpUrl:"(.*?)"/;
const itemShopDotRe = /-i\.(\d+)\.(\d+)/;
const itemShopPathRe = /\/(\d+)\/(\d+)/;
const ogTitleRe = /property="og:title" content="([^"]+)"/;
const ogImageRe = /property="og:image" content="([^"]+)"/;
const ogDescRe = /property="og:description" content="([^"]*)"/s;
// Shopee TH product images are served as:
//   https://down-th.img.susercontent.com/file/th-<hash>.webp
//   https://down-th.img.susercontent.com/file/th-<hash>@resize_w640_nl.webp
// Lookup by URL pattern (*/file/th-*.webp), not CSS class names, because
// Shopee's generated class names change between deploys.
const imgFileRe =
  /https:(?:\\?\/){2}down-th\.img\.susercontent\.com(?:\\?\/|\/)file(?:\\?\/|\/)(th-[a-z0-9@_.-]+\.webp)/gi;

function parseShopId(url: string): string | null {
  const dot = itemShopDotRe.exec(url);
  if (dot) return dot[1];
  const path = itemShopPathRe.exec(url);
  return path ? path[1] : null;
}

function parseItemId(url: string): string | null {
  const dot = itemShopDotRe.exec(url);
  if (dot) return dot[2];
  const path = itemShopPathRe.exec(url);
  return path ? path[2] : null;
}

function cleanTitle(raw: string): string {
  const suffix = ' | Shopee Thailand';
  const idx = raw.lastIndexOf(suffix);
  return idx > 0 ? raw.slice(0, idx) : raw;
}

async function fetchText(url: string): Promise<string> {
  const response = await fetch(url, {
    headers: {
      Accept:
        'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
      'Accept-Language': 'th-TH,th;q=0.9,en;q=0.8',
    },
  });
  if (!response.ok) {
    throw new ShopeeExtractException(`HTTP ${response.status}`);
  }
  return response.text();
}

/// Short links return an HTML page whose inline JS carries the real URL in
/// `{httpUrl:"..."}`. That URL is a JS-only interstitial, so we only use it
/// to read shopid/itemid and then build the canonical PDP URL.
async function resolveShortLink(rawUrl: string): Promise<string> {
  let uri: URL;
  try {
    uri = new URL(rawUrl.trim());
  } catch {
    throw new ShopeeExtractException('invalid URL');
  }
  if (uri.protocol !== 'https:') {
    throw new ShopeeExtractException('invalid URL');
  }
  if (uri.hostname.toLowerCase() !== 's.shopee.co.th') {
    return rawUrl.trim();
  }
  const body = await fetchText(rawUrl.trim());
  const match = httpUrlRe.exec(body);
  if (!match) {
    throw new ShopeeExtractException('short link did not resolve');
  }
  return match[1].replaceAll('\\/', '/').replaceAll('\\u0026', '&');
}

async function fetchProduct(shopId: string, itemId: string): Promise<ShopeeProduct> {
  const pdpUrl = `https://shopee.co.th/product/${shopId}/${itemId}`;
  const html = await fetchText(pdpUrl);
  if (html.length === 0) {
    throw new ShopeeExtractException('empty product page');
  }

  const title = ogTitleRe.exec(html)?.[1];
  if (!title) {
    throw new ShopeeExtractException('product page has no og:title');
  }
  const ogImage = ogImageRe.exec(html)?.[1];
  const description = ogDescRe.exec(html)?.[1];

  const files = new Set<string>();
  for (const match of html.matchAll(imgFileRe)) {
    const hash = shopeeImageHash(match[1]);
    if (hash) files.add(hash);
  }
  const fileList = [...files];
  if (ogImage) {
    const ogFile = shopeeImageHash(ogImage);
    const filtered = fileList.filter((f) => f !== ogFile);
    if (ogFile) filtered.unshift(ogFile);
    return buildProduct(shopId, itemId, title, filtered, description);
  }
  return buildProduct(shopId, itemId, title, fileList, description);
}

function buildProduct(
  shopId: string,
  itemId: string,
  title: string,
  files: string[],
  description?: string,
): ShopeeProduct {
  const media = files
    .map((f) => shopeeImageHash(f))
    .filter((hash) => hash.length > 0)
    .map((hash) => ({ hash, url: shopeeImageUrl(hash) }));
  return {
    shopId,
    itemId,
    title: cleanTitle(title),
    images: media.map((m) => m.url),
    media,
    description,
  };
}

export async function extractShopeeProduct(rawUrl: string): Promise<ShopeeProduct> {
  const resolved = await resolveShortLink(rawUrl);
  const shopId = parseShopId(resolved);
  const itemId = parseItemId(resolved);
  if (!shopId || !itemId) {
    throw new ShopeeExtractException('cannot find shopid/itemid in URL');
  }
  return fetchProduct(shopId, itemId);
}
