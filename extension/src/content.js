const PRODUCT_URL_RE = /\/product\/(\d+)\/(\d+)/;
const PRODUCT_SLUG_RE = /-i\.(\d+)\.(\d+)/;
const PRODUCT_CHANNEL = 'affiliate-video';

function findProductIds(url) {
  const m = url.match(PRODUCT_URL_RE) || url.match(PRODUCT_SLUG_RE);
  return m ? { shopId: m[1], itemId: m[2] } : null;
}

const IMAGE_EXT_RE = /\.(webp|jpe?g|png|gif)$/i;

// filename e.g. th-<hash>@resize_w1080_nl.webp. Strip the extension first,
// then split('@')[0] leaves the base hash.
function cleanHash(rawUrl) {
  const filename = rawUrl.split(/[?#]/)[0].split('/').pop();
  const hash = safeDecode(filename).replace(IMAGE_EXT_RE, '').split('@')[0];
  return hash || null;
}

// Malformed %-sequences in srcset URLs must not abort extraction.
function safeDecode(value) {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

function isVideo(element, url) {
  return (
    element?.tagName === 'VIDEO' ||
    element?.type?.toLowerCase().startsWith('video/') ||
    /\.(mp4|m3u8|webm)(?:[?#]|$)/i.test(url)
  );
}

// Shopee TH product images are served under /file/:
//   https://down-th.img.susercontent.com/file/<hash>.webp
//   https://down-th.img.susercontent.com/file/<hash>@resize_w640_nl.webp
//   https://down-th.img.susercontent.com/file/<hash>          (no extension)
// Hashes start with a region prefix (th-, cn-, ...) followed by digits.
// The extension sends only the hash; the App builds the display URL.
// Lookup by URL pattern (*/file/<hash>*), not CSS class names, because
// Shopee's generated class names change between deploys.
const PRODUCT_IMAGE_RE = /\/file\/(?:th|cn|my|sg|id|ph|vn|br)-[a-z0-9@_.-]+/i;

// Shopee rotates the contents of certain CDN assets daily: the hash's second
// dash-separated segment stays fixed (e.g. `11134258`) while the trailing
// segments change every day. Match on that segment instead of the full hash.
const EXCLUDED_HASH_SEGMENTS = new Set(['11134258']);

function isExcludedHash(hash) {
  return EXCLUDED_HASH_SEGMENTS.has(hash.split('-')[1]);
}

function extractMedia() {
  const mediaByHash = new Map();

  function addUrl(rawUrl, element) {
    if (!rawUrl) return;
    const url = rawUrl.trim();
    if (!url || isVideo(element, url)) return;
    if (!PRODUCT_IMAGE_RE.test(url)) return;
    const hash = cleanHash(url);
    if (!hash || !/^(th|cn|my|sg|id|ph|vn|br)-/i.test(hash)) return;
    if (isExcludedHash(hash)) return;
    if (mediaByHash.has(hash)) return;
    mediaByHash.set(hash, { hash });
  }

  function addSrcset(value, element) {
    if (!value) return;
    value.split(',').forEach((entry) => {
      const url = entry.trim().split(/\s+/)[0];
      addUrl(url, element);
    });
  }

  // Scan every <img>/<source> in the document. No class-name dependency:
  // Shopee's generated class names change between deploys.
  document.querySelectorAll('img, source').forEach((element) => {
    addUrl(element.currentSrc, element);
    addUrl(element.src, element);
    addSrcset(element.getAttribute('srcset'), element);
    addUrl(element.getAttribute('data-src'), element);
    addSrcset(element.getAttribute('data-srcset'), element);
    addUrl(element.getAttribute('data-lazy-src'), element);
    addUrl(element.getAttribute('data-original'), element);
  });

  // og:image is a reliable fallback for the main product image.
  const ogImage = document.querySelector('meta[property="og:image"]');
  if (ogImage?.content) addUrl(ogImage.content, null);

  // Some galleries render thumbnails as CSS background-image.
  document.querySelectorAll('[style*="susercontent"]').forEach((element) => {
    const style = element.getAttribute('style') || '';
    for (const match of style.matchAll(/url\((['"]?)([^)'"]+)\1\)/g)) {
      addUrl(match[2], element);
    }
  });

  return [...mediaByHash.values()];
}

function isGenericShopeeTitle(title) {
  const t = (title || '').trim().toLowerCase();
  return t === '' || t === 'shopee' || t === 'shopee thailand' || t === 'shopee ประเทศไทย';
}

// Prefer the live product <h1> and current document.title over og:title:
// Shopee is an SPA, so og:title can stay stuck on the previous product
// (or a generic page title) after navigating client-side.
function readLiveProductTitle() {
  const h1 = document.querySelector('h1')?.textContent?.trim() || '';
  if (!isGenericShopeeTitle(h1)) {
    return h1;
  }
  const docTitle = document.title.trim();
  if (!isGenericShopeeTitle(docTitle)) {
    return docTitle;
  }
  return document.querySelector('meta[property="og:title"]')?.content?.trim() || docTitle || h1;
}

function readSnapshot() {
  const ids = findProductIds(location.href);
  if (!ids) return null;

  const title = readLiveProductTitle();
  const description =
    document.querySelector('.UBe8YR')?.textContent?.trim() ||
    document.querySelector('meta[property="og:description"]')?.content?.trim() ||
    '';

  return {
    url: location.href,
    shopId: ids.shopId,
    itemId: ids.itemId,
    title,
    description,
    media: extractMedia(),
  };
}

let lastPayload = '';
let sendTimer;

function sendSnapshot() {
  clearTimeout(sendTimer);
  sendTimer = setTimeout(() => {
    const snapshot = readSnapshot();
    if (!snapshot) return;
    const payload = JSON.stringify(snapshot);
    if (payload === lastPayload) return;
    lastPayload = payload;
    chrome.runtime.sendMessage({
      type: PRODUCT_CHANNEL,
      snapshot,
    });
  }, 150);
}

sendSnapshot();

const observer = new MutationObserver(sendSnapshot);
observer.observe(document.documentElement, {
  childList: true,
  subtree: true,
  attributes: true,
  attributeFilter: ['src', 'srcset', 'data-src', 'content'],
});

document.addEventListener('load', sendSnapshot, true);
window.addEventListener('resize', sendSnapshot);
