import { afterEach, describe, expect, it, vi } from 'vitest';
import { parseGenerationRun, updateRunNote } from './generationRepository';

describe('generationRepository meta & notes', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('parses meta fields including references, resolution, duration, and userNote', () => {
    const view = parseGenerationRun({
      run: {
        id: 'run-1',
        status: 'succeeded',
        planRevision: 2,
        estimate: 6000,
        actual: 6000,
        createdAt: '2026-12-28T09:00:00Z',
      },
      scenes: [{ sceneId: 'scene-01', status: 'succeeded', durationSeconds: 15 }],
      meta: {
        resolution: '720p',
        aspectRatio: '9:16',
        durationSeconds: 15,
        references: [
          { type: 'product_image', url: 'https://img.example.com/1.jpg' },
          { type: 'character_image', url: 'https://img.example.com/c.png' },
        ],
        userNote: 'ชอบมุมกล้องช็อตแรก',
      },
    });

    expect(view.id).toBe('run-1');
    expect(view.resolution).toBe('720p');
    expect(view.aspectRatio).toBe('9:16');
    expect(view.durationSeconds).toBe(15);
    expect(view.references).toHaveLength(2);
    expect(view.userNote).toBe('ชอบมุมกล้องช็อตแรก');
  });

  it('sends PATCH /v1/generation-runs/:id on updateRunNote', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      text: async () =>
        JSON.stringify({
          run: { id: 'run-1', status: 'succeeded', estimate: 6000, actual: 6000 },
          scenes: [],
          meta: { userNote: 'เสียงเร็วไป', references: [] },
        }),
    });
    vi.stubGlobal('fetch', fetchMock);

    const updated = await updateRunNote('run-1', 'เสียงเร็วไป');
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toContain('/v1/generation-runs/run-1');
    expect(init.method).toBe('PATCH');
    expect(JSON.parse(String(init.body))).toEqual({ userNote: 'เสียงเร็วไป' });
    expect(updated.userNote).toBe('เสียงเร็วไป');
  });
});
