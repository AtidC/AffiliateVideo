const PRODUCT_URL_RE = /\/product\/(\d+)\/(\d+)/;
const PRODUCT_SLUG_RE = /-i\.(\d+)\.(\d+)/;
const PRODUCT_CHANNEL = 'affiliate-video';

const STOP_MARKER_TEXT = 'จากร้านเดียวกัน';
const SUSERCONTENT_MP4_RE =
  /^https:\/\/[^/?#]+\.susercontent\.com\/[^?#]*\.mp4(?:[?#].*)?$/i;
const IGNORED_TEXT_PARENTS = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE']);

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

function getAttr(element, name) {
  if (!element || typeof element.getAttribute !== 'function') return null;
  return element.getAttribute(name);
}

function findStopElement(root) {
  let found = null;
  function walk(node) {
    if (!node || found) return;
    if (node.nodeType === 3) {
      const parent = node.parentNode;
      const parentTag = (parent?.tagName || '').toUpperCase();
      if (IGNORED_TEXT_PARENTS.has(parentTag)) return;
      if ((node.nodeValue || '').trim() === STOP_MARKER_TEXT) {
        found = parent || node;
      }
      return;
    }
    if (node.nodeType !== 1) return;
    const tag = (node.tagName || '').toUpperCase();
    if (IGNORED_TEXT_PARENTS.has(tag)) return;
    const children = node.childNodes || [];
    for (let i = 0; i < children.length; i += 1) {
      walk(children[i]);
      if (found) return;
    }
  }
  walk(root);
  return found;
}

function buildOrderMap(root) {
  const order = new Map();
  let index = 0;
  function walk(node) {
    if (!node) return;
    order.set(node, index++);
    const children = node.childNodes || [];
    for (let i = 0; i < children.length; i += 1) {
      walk(children[i]);
    }
  }
  walk(root);
  return order;
}

function isAfterStop(element, stopElement, orderMap) {
  if (!stopElement || !element) return false;
  if (typeof stopElement.compareDocumentPosition === 'function') {
    const pos = stopElement.compareDocumentPosition(element);
    // DOCUMENT_POSITION_FOLLOWING (4) or DOCUMENT_POSITION_CONTAINED_BY (16)
    return Boolean(pos & (4 | 16));
  }
  if (orderMap) {
    const stopIdx = orderMap.get(stopElement);
    const elIdx = orderMap.get(element);
    if (stopIdx !== undefined && elIdx !== undefined) {
      return elIdx >= stopIdx;
    }
  }
  return false;
}

function collectElements(root, selector, predicate) {
  if (root && typeof root.querySelectorAll === 'function') {
    try {
      return Array.from(root.querySelectorAll(selector));
    } catch {
      // Fall through to recursive collector.
    }
  }
  const out = [];
  function walk(node) {
    if (!node) return;
    if (node.nodeType === 1) {
      const tag = (node.tagName || '').toUpperCase();
      if (IGNORED_TEXT_PARENTS.has(tag)) return;
      if (predicate(node)) out.push(node);
    }
    const children = node.childNodes || [];
    for (let i = 0; i < children.length; i += 1) {
      walk(children[i]);
    }
  }
  walk(root);
  return out;
}

function extractMediaFromRoot(root, doc) {
  const mediaByHash = new Map();
  const videoSet = new Set();
  const stopElement = findStopElement(root);
  const orderMap =
    stopElement && typeof stopElement.compareDocumentPosition !== 'function'
      ? buildOrderMap(root)
      : null;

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

  function addVideoUrl(rawUrl) {
    if (!rawUrl) return;
    const url = rawUrl.trim();
    if (!url || !SUSERCONTENT_MP4_RE.test(url)) return;
    videoSet.add(url);
  }

  function addSrcset(value, element) {
    if (!value) return;
    value.split(',').forEach((entry) => {
      const url = entry.trim().split(/\s+/)[0];
      addUrl(url, element);
    });
  }

  // Scan every <img>/<source>/<video> in the document in DOM order, stopping
  // immediately once media appears after "จากร้านเดียวกัน".
  const mediaElements = collectElements(root, 'img, source, video', (node) => {
    const tag = (node.tagName || '').toUpperCase();
    return tag === 'IMG' || tag === 'SOURCE' || tag === 'VIDEO';
  });
  for (let i = 0; i < mediaElements.length; i += 1) {
    const element = mediaElements[i];
    if (isAfterStop(element, stopElement, orderMap)) break;
    const tag = (element.tagName || '').toUpperCase();
    if (tag === 'VIDEO') {
      addVideoUrl(element.currentSrc);
      addVideoUrl(element.src);
      addVideoUrl(getAttr(element, 'data-src'));
      addUrl(getAttr(element, 'poster') || element.poster, null);
      continue;
    }
    addUrl(element.currentSrc, element);
    addUrl(element.src, element);
    addSrcset(getAttr(element, 'srcset'), element);
    addUrl(getAttr(element, 'data-src'), element);
    addSrcset(getAttr(element, 'data-srcset'), element);
    addUrl(getAttr(element, 'data-lazy-src'), element);
    addUrl(getAttr(element, 'data-original'), element);
    if (tag === 'SOURCE') {
      addVideoUrl(element.src);
      addVideoUrl(getAttr(element, 'data-src'));
    }
  }

  // og:image / og:video are reliable fallbacks for the main product media.
  if (doc && typeof doc.querySelector === 'function') {
    const ogImage = doc.querySelector('meta[property="og:image"]');
    if (ogImage?.content) addUrl(ogImage.content, null);

    [
      'meta[property="og:video"]',
      'meta[property="og:video:url"]',
      'meta[property="og:video:secure_url"]',
    ].forEach((selector) => {
      const meta = doc.querySelector(selector);
      if (meta?.content) addVideoUrl(meta.content);
    });
  }

  // Some galleries render thumbnails as CSS background-image.
  const styledElements = collectElements(root, '[style*="susercontent"]', (node) =>
    (getAttr(node, 'style') || '').includes('susercontent'),
  );
  for (let i = 0; i < styledElements.length; i += 1) {
    const element = styledElements[i];
    if (isAfterStop(element, stopElement, orderMap)) break;
    const style = getAttr(element, 'style') || '';
    for (const match of style.matchAll(/url\((['"]?)([^)'"]+)\1\)/g)) {
      addUrl(match[2], element);
      addVideoUrl(match[2]);
    }
  }

  return {
    media: [...mediaByHash.values()],
    videos: [...videoSet],
  };
}

function extractMedia() {
  const root = document.body || document.documentElement;
  return extractMediaFromRoot(root, document);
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
  const extracted = extractMedia();

  return {
    url: location.href,
    shopId: ids.shopId,
    itemId: ids.itemId,
    title,
    description,
    media: extracted.media,
    videos: extracted.videos,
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

if (typeof chrome !== 'undefined' && chrome.runtime && typeof document !== 'undefined') {
  sendSnapshot();

  const observer = new MutationObserver(sendSnapshot);
  observer.observe(document.documentElement, {
    childList: true,
    subtree: true,
    attributes: true,
    attributeFilter: ['src', 'srcset', 'data-src', 'content', 'poster'],
  });

  document.addEventListener('load', sendSnapshot, true);
  document.addEventListener('loadedmetadata', sendSnapshot, true);
  window.addEventListener('resize', sendSnapshot);
}

if (typeof module !== 'undefined' && module.exports) {
  module.exports = {
    STOP_MARKER_TEXT,
    SUSERCONTENT_MP4_RE,
    extractMediaFromRoot,
  };
}
