import { describe, expect, it } from 'vitest';
import { buildPreviewRequest, VIDEO_FORMAT } from './creativeRepository';

describe('buildPreviewRequest', () => {
  it('always uses the fixed 9:16 video format', () => {
    const request = buildPreviewRequest({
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
