import { describe, expect, it, vi } from 'vitest';
import { buildPromptRequest, VIDEO_FORMAT } from './promptRepository';

describe('buildPromptRequest', () => {
  it('always uses the fixed 9:16 video format', () => {
    const request = buildPromptRequest({
      projectId: 'project-1',
      productTitle: 'สินค้า',
      productFacts: [],
      unknowns: [],
      brief: '',
      character: 'AI-designed character',
    });

    expect(VIDEO_FORMAT).toBe('9:16');
    expect(request.format).toBe('9:16');
  });
});

describe('generateVideoPrompt input', () => {
  it('accepts optional durationSeconds and characterImageUrl', async () => {
    const { generateVideoPrompt } = await import('./promptRepository');
    const { api } = await import('../../core/api/client');
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({
      projectId: 'p1',
      revision: 1,
      status: 'draft',
      productTitle: 'สินค้า',
      character: 'ch',
      visualDirection: 'v',
      videoPrompt: '[OVERVIEW]',
      scenes: [],
    });

    await generateVideoPrompt({
      projectId: 'p1',
      productTitle: 'สินค้า',
      productFacts: [],
      unknowns: [],
      brief: '',
      character: 'AI-designed character',
      format: '9:16',
      productImages: ['https://cf.shopee.co.th/file/a'],
      durationSeconds: 20,
      characterImageUrl: 'https://example.com/face.jpg',
    });

    expect(postSpy).toHaveBeenCalledWith(
      '/v1/projects/p1/prompt',
      expect.objectContaining({
        durationSeconds: 20,
        characterImageUrl: 'https://example.com/face.jpg',
        productImages: ['https://cf.shopee.co.th/file/a'],
      }),
      undefined,
    );
    postSpy.mockRestore();
  });
});

describe('buildRecoveryPromptInput', () => {
  it('rebuilds input with saved character and voice reference', async () => {
    const { buildRecoveryPromptInput } = await import('./promptRepository');
    const input = buildRecoveryPromptInput(
      {
        id: 'proj-rec-1',
        ownerId: 'u1',
        productUrl: 'https://shopee.co.th/product/1/2',
        productTitle: 'เดรสผ้าฝ้าย',
        referenceImages: ['https://cdn.example.com/p1.jpg'],
        brief: 'ถ่ายที่คาเฟ่',
        format: '9:16',
        status: 'draft',
        createdAt: '2026-12-31T00:00:00Z',
        updatedAt: '2026-12-31T00:00:00Z',
        characterId: 'char-1',
      },
      {
        id: 'char-1',
        name: 'มิ้นท์',
        sourceUri: 'https://cdn.example.com/char.jpg',
        voiceAudioUri: 'https://cdn.example.com/voice.wav',
      },
    );

    expect(input.projectId).toBe('proj-rec-1');
    expect(input.productTitle).toBe('เดรสผ้าฝ้าย');
    expect(input.brief).toBe('ถ่ายที่คาเฟ่');
    expect(input.productImages).toEqual(['https://cdn.example.com/p1.jpg']);
    expect(input.characterImageUrl).toBe('https://cdn.example.com/char.jpg');
    expect(input.voiceAudioUrl).toBe('https://cdn.example.com/voice.wav');
    expect(input.voiceMode).toBe('character');
    expect(input.cast).toEqual([
      {
        id: 'char-1',
        name: 'มิ้นท์',
        visualSource: 'saved',
        characterId: 'char-1',
        imageUrl: 'https://cdn.example.com/char.jpg',
        referenceTraits: ['face', 'hair', 'body'],
        voiceSource: 'voice_reference',
        audioUrl: 'https://cdn.example.com/voice.wav',
      },
    ]);
  });

  it('rebuilds input cleanly without character', async () => {
    const { buildRecoveryPromptInput } = await import('./promptRepository');
    const input = buildRecoveryPromptInput({
      id: 'proj-rec-2',
      ownerId: 'u1',
      productUrl: '',
      productTitle: 'เซรั่ม',
      referenceImages: ['https://cdn.example.com/p2.jpg'],
      format: '9:16',
      status: 'draft',
      createdAt: '2026-12-31T00:00:00Z',
      updatedAt: '2026-12-31T00:00:00Z',
    });

    expect(input.projectId).toBe('proj-rec-2');
    expect(input.cast).toBeUndefined();
    expect(input.characterImageUrl).toBeUndefined();
    expect(input.durationSeconds).toBe(15);
    expect(input.archetype).toBe('presenter');
  });
});
