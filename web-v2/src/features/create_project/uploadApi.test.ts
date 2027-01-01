import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '../../core/api/client';
import {
  MAX_UPLOAD_IMAGE_BYTES,
  MAX_UPLOAD_IMAGE_DIMENSION,
  optimizeImageForUpload,
  uploadImageViaPresignedUrl,
} from './uploadApi';

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('optimizeImageForUpload', () => {
  it('returns the original blob when document is unavailable (non-browser runtime)', async () => {
    const file = new Blob([new Uint8Array(MAX_UPLOAD_IMAGE_BYTES + 10)], { type: 'image/png' });
    const result = await optimizeImageForUpload(file, 'image/png');
    expect(result.blob).toBe(file);
    expect(result.contentType).toBe('image/png');
  });

  it('keeps small images within dimension and byte limits untouched', async () => {
    const close = vi.fn();
    vi.stubGlobal('document', { createElement: vi.fn() });
    vi.stubGlobal(
      'createImageBitmap',
      vi.fn().mockResolvedValue({ width: 800, height: 600, close }),
    );
    const small = new Blob([new Uint8Array(1024)], { type: 'image/png' });
    const result = await optimizeImageForUpload(small, 'image/png');
    expect(result.blob).toBe(small);
    expect(result.contentType).toBe('image/png');
    expect(close).toHaveBeenCalledTimes(1);
  });

  it('resizes oversized images to <= 1280px longest side and encodes as JPEG 0.85', async () => {
    const close = vi.fn();
    const fillRect = vi.fn();
    const drawImage = vi.fn();
    const ctx = {
      fillStyle: '',
      imageSmoothingEnabled: false,
      imageSmoothingQuality: 'low',
      fillRect,
      drawImage,
    };
    const compressedBlob = new Blob([new Uint8Array(5000)], { type: 'image/jpeg' });
    const toBlob = vi.fn((cb: (b: Blob | null) => void, type?: string, quality?: number) => {
      expect(type).toBe('image/jpeg');
      expect(quality).toBe(0.85);
      cb(compressedBlob);
    });
    const canvas = {
      width: 0,
      height: 0,
      getContext: vi.fn().mockReturnValue(ctx),
      toBlob,
    };
    vi.stubGlobal('document', {
      createElement: vi.fn().mockReturnValue(canvas),
    });
    vi.stubGlobal(
      'createImageBitmap',
      vi.fn().mockResolvedValue({ width: 2560, height: 1920, close }),
    );

    const large = new Blob([new Uint8Array(900_000)], { type: 'image/png' });
    const result = await optimizeImageForUpload(large, 'image/png');

    expect(canvas.width).toBe(MAX_UPLOAD_IMAGE_DIMENSION);
    expect(canvas.height).toBe(960);
    expect(fillRect).toHaveBeenCalledWith(0, 0, MAX_UPLOAD_IMAGE_DIMENSION, 960);
    expect(drawImage).toHaveBeenCalledTimes(1);
    expect(result.blob).toBe(compressedBlob);
    expect(result.contentType).toBe('image/jpeg');
    expect(close).toHaveBeenCalledTimes(1);
  });

  it('falls back safely to the original blob when decoding throws', async () => {
    vi.stubGlobal('document', { createElement: vi.fn() });
    vi.stubGlobal('createImageBitmap', vi.fn().mockRejectedValue(new Error('decode failed')));
    const file = new Blob([new Uint8Array(1000)], { type: 'image/webp' });
    const result = await optimizeImageForUpload(file, 'image/webp');
    expect(result.blob).toBe(file);
    expect(result.contentType).toBe('image/webp');
  });
});

describe('uploadImageViaPresignedUrl', () => {
  it('forwards the optimized contentType and blob to presigned API and PUT upload', async () => {
    const compressedBlob = new Blob([new Uint8Array(1234)], { type: 'image/jpeg' });
    const close = vi.fn();
    vi.stubGlobal('document', {
      createElement: vi.fn().mockReturnValue({
        width: 0,
        height: 0,
        getContext: () => ({
          fillStyle: '',
          imageSmoothingEnabled: false,
          imageSmoothingQuality: 'low',
          fillRect: vi.fn(),
          drawImage: vi.fn(),
        }),
        toBlob: (cb: (b: Blob | null) => void) => cb(compressedBlob),
      }),
    });
    vi.stubGlobal(
      'createImageBitmap',
      vi.fn().mockResolvedValue({ width: 2000, height: 1000, close }),
    );
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({
      uploadUrl: 'https://storage.example.com/upload',
      publicUrl: 'https://cdn.example.com/final.jpg',
      uploadHeaders: { 'x-test': '1' },
    });
    const fetchSpy = vi.fn().mockResolvedValue({ ok: true });
    vi.stubGlobal('fetch', fetchSpy);

    const raw = new Blob([new Uint8Array(600_000)], { type: 'image/png' });
    const publicUrl = await uploadImageViaPresignedUrl(raw, 'image/png');

    expect(publicUrl).toBe('https://cdn.example.com/final.jpg');
    expect(postSpy).toHaveBeenCalledWith('/v1/uploads/image', { contentType: 'image/jpeg' });
    expect(fetchSpy).toHaveBeenCalledWith('https://storage.example.com/upload', {
      method: 'PUT',
      headers: { 'x-test': '1' },
      body: compressedBlob,
    });
  });
});
