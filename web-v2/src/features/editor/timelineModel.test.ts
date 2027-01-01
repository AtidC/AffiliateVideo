import { describe, expect, it } from 'vitest';
import {
  addClipToTrack,
  clipDuration,
  cycleClipSpeed,
  cycleClipVolume,
  deleteClip,
  emptyTimeline,
  moveClip,
  moveClipBetweenTracks,
  reorderVideoClip,
  splitClipAt,
  trimClip,
  type EditorClip,
} from './timelineModel';

const mkClip = (overrides: Partial<EditorClip> = {}): EditorClip => ({
  id: 'c1',
  srcId: 's1',
  type: 'video',
  start: 0,
  srcIn: 0,
  srcOut: 6,
  speed: 1,
  volume: 100,
  label: 'Shot 1',
  color: '#333',
  sourceUrl: 'https://cdn.example.com/v1.mp4',
  maxDur: 6,
  ...overrides,
});

describe('timelineModel', () => {
  it('adds and reflows video clips end-to-end', () => {
    let t = emptyTimeline();
    t = addClipToTrack(t, 'video', mkClip({ id: 'c1', srcOut: 5, maxDur: 5 }));
    t = addClipToTrack(t, 'video', mkClip({ id: 'c2', start: 99, srcOut: 4, maxDur: 4 }));
    expect(t.video.map((c) => c.start)).toEqual([0, 5]);
    expect(t.video.map((c) => c.id)).toEqual(['c1', 'c2']);
  });

  it('splits a clip at playhead and rejects splits too close to edges', () => {
    const t = addClipToTrack(emptyTimeline(), 'video', mkClip({ id: 'c1', srcOut: 6, maxDur: 6 }));
    expect(splitClipAt(t, 'video', 'c1', 0.2, 'c2')).toBeNull();
    expect(splitClipAt(t, 'video', 'c1', 5.8, 'c2')).toBeNull();

    const split = splitClipAt(t, 'video', 'c1', 2.5, 'c2');
    expect(split).not.toBeNull();
    expect(split!.video.map((c) => [c.id, clipDuration(c), c.start])).toEqual([
      ['c1', 2.5, 0],
      ['c2', 3.5, 2.5],
    ]);
  });

  it('cycles speed, volume, deletes, and reorders video clips', () => {
    let t = emptyTimeline();
    t = addClipToTrack(t, 'video', mkClip({ id: 'c1', srcOut: 4, maxDur: 4 }));
    t = addClipToTrack(t, 'video', mkClip({ id: 'c2', srcOut: 6, maxDur: 6 }));

    t = cycleClipSpeed(t, 'video', 'c1');
    expect(t.video[0].speed).toBe(2);
    expect(clipDuration(t.video[0])).toBe(2);
    expect(t.video[1].start).toBe(2);

    t = cycleClipVolume(t, 'video', 'c1');
    expect(t.video[0].volume).toBe(150);

    t = reorderVideoClip(t, 'c1');
    expect(t.video.map((c) => c.id)).toEqual(['c2', 'c1']);
    expect(t.video[0].start).toBe(0);
    expect(t.video[1].start).toBe(6);

    t = deleteClip(t, 'video', 'c2');
    expect(t.video.map((c) => [c.id, c.start])).toEqual([['c1', 0]]);
  });

  it('clamps trim to min 0.5s and source maxDur', () => {
    const t = addClipToTrack(emptyTimeline(), 'video', mkClip({ id: 'c1', srcIn: 1, srcOut: 5, maxDur: 6 }));
    const shrunk = trimClip(t, 'video', 'c1', 'right', -10);
    expect(clipDuration(shrunk.video[0])).toBe(0.5);

    const extended = trimClip(t, 'video', 'c1', 'right', 20);
    expect(extended.video[0].srcOut).toBe(6);
  });

  it('repositions audio clips freely without reflowing', () => {
    let t = addClipToTrack(
      emptyTimeline(),
      'voice',
      mkClip({ id: 'a1', type: 'voice', start: 1, srcOut: 3, maxDur: 3 }),
    );
    t = moveClip(t, 'voice', 'a1', 4.5);
    expect(t.voice[0].start).toBe(4.5);
  });

  it('adds and moves clips freely on temp track and between video and temp', () => {
    let t = emptyTimeline();
    t = addClipToTrack(t, 'video', mkClip({ id: 'v1', srcOut: 4, maxDur: 4 }));
    t = addClipToTrack(t, 'video', mkClip({ id: 'v2', srcOut: 5, maxDur: 5 }));
    t = addClipToTrack(
      t,
      'temp',
      mkClip({ id: 't1', type: 'temp', start: 3.5, srcOut: 2, maxDur: 2 }),
    );
    expect(t.temp[0].start).toBe(3.5);

    // Move v1 from main video track to temp staging slot at 7.5s
    t = moveClipBetweenTracks(t, 'video', 'temp', 'v1', 7.5);
    expect(t.video.map((c) => [c.id, c.start])).toEqual([['v2', 0]]);
    expect(t.temp.find((c) => c.id === 'v1')).toMatchObject({
      type: 'temp',
      start: 7.5,
    });
    expect(t.temp.find((c) => c.id === 't1')?.start).toBe(3.5);

    // Move t1 from temp back to main video track at 0s (before v2)
    t = moveClipBetweenTracks(t, 'temp', 'video', 't1', 0);
    expect(t.temp.map((c) => c.id)).toEqual(['v1']);
    expect(t.video.map((c) => [c.id, c.type, c.start])).toEqual([
      ['t1', 'video', 0],
      ['v2', 'video', 2],
    ]);
  });
});
