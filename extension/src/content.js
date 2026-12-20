const PRODUCT_URL_RE = /\/product\/(\d+)\/(\d+)/;
const PRODUCT_SLUG_RE = /-i\.(\d+)\.(\d+)/;
const PRODUCT_CHANNEL = 'affiliate-video';

function findProductIds(url) {
  const m = url.match(PRODUCT_URL_RE) || url.match(PRODUCT_SLUG_RE);
  return m ? { shopId: m[1], itemId: m[2] } : null;
}

function cleanHash(rawUrl) {
  const match = rawUrl.match(/\/file\/([^@/?#]+)/);
  if (match) {
    return decodeURIComponent(match[1]).replace(/@.*$/, '');
  }
  const path = rawUrl.split(/[?#]/)[0].split('/').pop();
  return path ? decodeURIComponent(path) : null;
}

function isVideo(element, url) {
  return (
    element.tagName === 'VIDEO' ||
    element.type?.toLowerCase().startsWith('video/') ||
    /\.(mp4|m3u8|webm)(?:[?#]|$)/i.test(url)
  );
}

function extractMedia() {
  const mediaByHash = new Map();
  const containers = document.querySelectorAll('.C21rQm, .Q4TGvu');

  function addElement(element) {
    const values = [];
    values.push(
      element.src,
      element.dataset?.src,
      element.srcset,
      element.content,
    );

    values.filter(Boolean).forEach((value) => {
      value.split(',').forEach((entry) => {
        const parts = entry.trim().split(/\s+/);
        const url = parts[0];
        if (isVideo(element, url)) return;
        const hash = cleanHash(url);
        if (!hash) return;
        mediaByHash.set(hash, {
          hash,
          url: `https://down-th.img.susercontent.com/file/${hash}`,
        });
      });
    });
  }

  containers.forEach((container) => {
    if (container.matches?.('img, source, video')) {
      addElement(container);
    }
    container
      .querySelectorAll('img, source')
      .forEach((element) => addElement(element));
  });

  const ogImage = document.querySelector('meta[property="og:image"]');
  if (ogImage?.content) {
    addElement({ content: ogImage.content });
  }

  return [...mediaByHash.values()];
}

function readSnapshot() {
  const ids = findProductIds(location.href);
  if (!ids) return null;

  const title =
    document.querySelector('meta[property="og:title"]')?.content?.trim() ||
    document.title.trim();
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
