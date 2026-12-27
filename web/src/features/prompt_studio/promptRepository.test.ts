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
