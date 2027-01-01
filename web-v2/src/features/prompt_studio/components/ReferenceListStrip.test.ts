import { describe, expect, it } from 'vitest';
import { buildReferenceListItems } from './ReferenceListStrip';

describe('buildReferenceListItems', () => {
  it('assigns deterministic @Image, @Audio, and @Video codes matching HappyWan order with cast model', () => {
    const items = buildReferenceListItems({
      productImages: ['https://img/p1.jpg', '  ', 'https://img/p2.jpg'],
      cast: [
        {
          id: 'c1',
          name: 'น้องเมย์',
          visualSource: 'saved',
          imageUrl: 'https://img/char1.jpg',
          voiceSource: 'voice_reference',
          audioUrl: 'https://aud/may.wav',
        },
        {
          id: 'c2',
          name: 'เพื่อนหลังกล้อง',
          visualSource: 'offscreen',
          imageUrl: 'https://img/should-ignore.jpg',
          voiceSource: 'ai',
        },
      ],
      clipAudio: {
        noSpeech: false,
        narrator: {
          enabled: true,
          source: 'voice_reference',
          audioUrl: 'https://aud/vo.wav',
        },
        bgm: {
          mode: 'bgm_reference',
          audioUrl: 'https://aud/bgm.mp3',
        },
      },
      videoReferences: [
        { url: 'https://vid/v1.mp4', startSec: 5, endSec: 12, purpose: 'demo_action' },
        { url: 'https://vid/v2.mp4', startSec: 0, endSec: 0, purpose: 'camera_motion' },
      ],
      mappings: [
        { code: '@image1', role: 'สินค้าหลัก', retain: 'ลายทางขาวดำ' },
      ],
    });

    expect(items).toEqual([
      {
        code: '@Image1',
        kind: 'image',
        refType: 'product_image',
        url: 'https://img/p1.jpg',
        label: 'สินค้า',
        tooltip: 'สินค้าหลัก · คงไว้: ลายทางขาวดำ',
      },
      {
        code: '@Image2',
        kind: 'image',
        refType: 'product_image',
        url: 'https://img/p2.jpg',
        label: 'สินค้า',
      },
      {
        code: '@Image3',
        kind: 'image',
        refType: 'character_image',
        url: 'https://img/char1.jpg',
        label: 'น้องเมย์',
      },
      {
        code: '@Audio1',
        kind: 'audio',
        refType: 'voice_audio',
        url: 'https://aud/may.wav',
        label: 'เสียงพูด',
      },
      {
        code: '@Audio2',
        kind: 'audio',
        refType: 'voice_audio',
        url: 'https://aud/vo.wav',
        label: 'เสียงพูด',
      },
      {
        code: '@Audio3',
        kind: 'audio',
        refType: 'bgm_audio',
        url: 'https://aud/bgm.mp3',
        label: 'BGM',
      },
      {
        code: '@Video1',
        kind: 'video',
        refType: 'reference_video',
        url: 'https://vid/v1.mp4',
        label: '00:05–00:12',
      },
      {
        code: '@Video2',
        kind: 'video',
        refType: 'reference_video',
        url: 'https://vid/v2.mp4',
        label: 'วิดีโอ',
      },
    ]);
  });

  it('handles legacy characterImageUrl and voiceAudioUrl fallback cleanly', () => {
    const items = buildReferenceListItems({
      productImages: ['https://img/p1.jpg'],
      characterImageUrl: 'https://img/char.png',
      voiceAudioUrl: 'https://aud/v1.wav',
      secondaryVoiceAudioUrl: 'https://aud/v2.wav',
    });

    expect(items.map((i) => ({ code: i.code, kind: i.kind, label: i.label }))).toEqual([
      { code: '@Image1', kind: 'image', label: 'สินค้า' },
      { code: '@Image2', kind: 'image', label: 'ตัวละคร' },
      { code: '@Audio1', kind: 'audio', label: 'เสียงพูด' },
      { code: '@Audio2', kind: 'audio', label: 'เสียงพูด' },
    ]);
  });
});
