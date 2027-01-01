import { test } from 'node:test';
import assert from 'node:assert/strict';
import content from '../src/content.js';

const { extractMediaFromRoot } = content;

function el(tagName, attrs = {}, children = []) {
  const node = {
    nodeType: 1,
    tagName: tagName.toUpperCase(),
    src: attrs.src || '',
    currentSrc: attrs.currentSrc || '',
    poster: attrs.poster || '',
    type: attrs.type || '',
    childNodes: [],
    parentNode: null,
    getAttribute(name) {
      return Object.prototype.hasOwnProperty.call(attrs, name) ? attrs[name] : null;
    },
  };
  for (const child of children) {
    child.parentNode = node;
    node.childNodes.push(child);
  }
  return node;
}

function text(value) {
  return { nodeType: 3, nodeValue: value, parentNode: null };
}

function fakeDoc(metas = {}) {
  return {
    querySelector(selector) {
      return metas[selector] ? { content: metas[selector] } : null;
    },
  };
}

test('extracts product images and susercontent mp4 videos in original scan order', () => {
  const root = el('body', {}, [
    el('img', { src: 'https://down-th.img.susercontent.com/file/th-11134207-aaa.webp' }),
    el('img', { src: 'https://down-th.img.susercontent.com/file/th-11134258-excluded.webp' }),
    el('video', {
      src: 'https://down-ws-sg.vod.susercontent.com/api/v4/11110105/mms/main.mp4',
      poster: 'https://down-th.img.susercontent.com/file/sg-11110106-poster.webp',
    }),
    el('video', {}, [
      el('source', {
        src: 'https://down-tx-sg.vod.susercontent.com/api/v4/11110105/mms/alt.mp4?v=1',
        type: 'video/mp4',
      }),
      el('source', { src: 'https://other.cdn.com/ignore.mp4', type: 'video/mp4' }),
      el('source', {
        src: 'https://down-ws-sg.vod.susercontent.com/api/v4/stream.m3u8',
        type: 'application/x-mpegURL',
      }),
    ]),
    el('video', {
      'data-src': 'https://cvf.shopee.susercontent.com/file/demo.webm',
    }),
    el('video', {
      'data-src': 'https://down-ws-sg.vod.susercontent.com/file/data-src.mp4',
    }),
    el('div', {
      style: 'background-image:url(https://down-th.img.susercontent.com/file/th-11134207-bg.webp)',
    }),
  ]);

  const doc = fakeDoc({
    'meta[property="og:image"]': 'https://down-th.img.susercontent.com/file/th-11134207-og.webp',
    'meta[property="og:video"]': 'https://down-ws-sg.vod.susercontent.com/api/v4/og-video.mp4',
  });

  const result = extractMediaFromRoot(root, doc);
  assert.deepEqual(
    result.media.map((m) => m.hash),
    ['th-11134207-aaa', 'sg-11110106-poster', 'th-11134207-og', 'th-11134207-bg'],
  );
  assert.deepEqual(result.videos, [
    'https://down-ws-sg.vod.susercontent.com/api/v4/11110105/mms/main.mp4',
    'https://down-tx-sg.vod.susercontent.com/api/v4/11110105/mms/alt.mp4?v=1',
    'https://down-ws-sg.vod.susercontent.com/file/data-src.mp4',
    'https://down-ws-sg.vod.susercontent.com/api/v4/og-video.mp4',
  ]);
});

test('stops scanning immediately when media appears after "จากร้านเดียวกัน"', () => {
  const root = el('body', {}, [
    el('script', {}, [text('จากร้านเดียวกัน')]),
    el('style', {}, [text('จากร้านเดียวกัน')]),
    el('span', {}, [text('ซื้อเพิ่มจากร้านเดียวกัน ลดเพิ่ม')]),
    el('section', {}, [
      el('img', { src: 'https://down-th.img.susercontent.com/file/th-11134207-before.webp' }),
      el('video', { src: 'https://down-ws-sg.vod.susercontent.com/file/before.mp4' }),
      el('div', {
        style: 'background-image:url(https://down-th.img.susercontent.com/file/th-11134207-bg-before.webp)',
      }),
    ]),
    el('section', {}, [
      el('h2', {}, [text('จากร้านเดียวกัน')]),
      el('img', { src: 'https://down-th.img.susercontent.com/file/th-11134207-after.webp' }),
      el('video', { src: 'https://down-ws-sg.vod.susercontent.com/file/after.mp4' }),
      el('div', {
        style: 'background-image:url(https://down-th.img.susercontent.com/file/th-11134207-bg-after.webp)',
      }),
    ]),
  ]);

  const result = extractMediaFromRoot(root, fakeDoc());
  assert.deepEqual(
    result.media.map((m) => m.hash),
    ['th-11134207-before', 'th-11134207-bg-before'],
  );
  assert.deepEqual(result.videos, [
    'https://down-ws-sg.vod.susercontent.com/file/before.mp4',
  ]);
});
