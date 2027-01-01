export type TrackKind = 'video' | 'temp' | 'voice' | 'music';

export interface EditorClip {
  id: string;
  srcId: string;
  type: TrackKind;
  start: number;
  srcIn: number;
  srcOut: number;
  speed: number;
  volume: number; // 0-200
  label: string;
  color: string;
  sourceUrl: string;
  isLocalFile?: boolean;
  thumbnailUrl?: string;
  maxDur: number;
}

export interface TimelineState {
  video: EditorClip[];
  temp: EditorClip[];
  voice: EditorClip[];
  music: EditorClip[];
}

export const MIN_CLIP_DURATION = 0.5;
export const SPEED_CYCLE = [0.5, 1, 2];
export const VOLUME_CYCLE = [0, 50, 100, 150];

export function emptyTimeline(): TimelineState {
  return { video: [], temp: [], voice: [], music: [] };
}

export function cloneTimeline(state: TimelineState): TimelineState {
  return {
    video: state.video.map((c) => ({ ...c })),
    temp: state.temp.map((c) => ({ ...c })),
    voice: state.voice.map((c) => ({ ...c })),
    music: state.music.map((c) => ({ ...c })),
  };
}

export function clipDuration(clip: EditorClip): number {
  const speed = clip.speed > 0 ? clip.speed : 1;
  return Math.max(MIN_CLIP_DURATION, (clip.srcOut - clip.srcIn) / speed);
}

export function totalTimelineDuration(state: TimelineState, minFloor = 10): number {
  let max = minFloor;
  for (const list of [state.video, state.temp, state.voice, state.music]) {
    for (const c of list) {
      max = Math.max(max, c.start + clipDuration(c));
    }
  }
  return Math.ceil(max);
}

export function reflowVideoTrack(clips: EditorClip[]): EditorClip[] {
  const sorted = [...clips].sort((a, b) => a.start - b.start);
  let cursor = 0;
  return sorted.map((c) => {
    const next = { ...c, start: Math.round(cursor * 1000) / 1000 };
    cursor += clipDuration(next);
    return next;
  });
}

export function addClipToTrack(
  state: TimelineState,
  track: TrackKind,
  clip: EditorClip,
): TimelineState {
  const next = cloneTimeline(state);
  const list = next[track];
  if (track === 'video') {
    const end = list.reduce((m, c) => Math.max(m, c.start + clipDuration(c)), 0);
    const start = Number.isFinite(clip.start) ? Math.min(clip.start, end) : end;
    next.video = reflowVideoTrack([...list, { ...clip, start }]);
  } else {
    next[track] = [...list, { ...clip, start: Math.max(0, clip.start) }];
  }
  return next;
}

export function splitClipAt(
  state: TimelineState,
  track: TrackKind,
  clipId: string,
  playhead: number,
  newId: string,
): TimelineState | null {
  const list = state[track];
  const idx = list.findIndex((c) => c.id === clipId);
  if (idx < 0) return null;
  const clip = list[idx];
  const dur = clipDuration(clip);
  if (playhead <= clip.start + 0.4 || playhead >= clip.start + dur - 0.4) {
    return null;
  }
  const splitOffset = (playhead - clip.start) * (clip.speed || 1);
  const left: EditorClip = { ...clip, srcOut: clip.srcIn + splitOffset };
  const right: EditorClip = {
    ...clip,
    id: newId,
    start: playhead,
    srcIn: clip.srcIn + splitOffset,
  };
  const nextList = [...list];
  nextList.splice(idx, 1, left, right);
  const next = cloneTimeline(state);
  next[track] = track === 'video' ? reflowVideoTrack(nextList) : nextList;
  return next;
}

export function deleteClip(
  state: TimelineState,
  track: TrackKind,
  clipId: string,
): TimelineState {
  const next = cloneTimeline(state);
  const filtered = next[track].filter((c) => c.id !== clipId);
  next[track] = track === 'video' ? reflowVideoTrack(filtered) : filtered;
  return next;
}

export function cycleClipSpeed(
  state: TimelineState,
  track: TrackKind,
  clipId: string,
): TimelineState {
  const next = cloneTimeline(state);
  const list = next[track].map((c) => {
    if (c.id !== clipId) return c;
    const curIdx = SPEED_CYCLE.indexOf(c.speed);
    const nextSpeed = SPEED_CYCLE[(curIdx + 1) % SPEED_CYCLE.length];
    return { ...c, speed: nextSpeed };
  });
  next[track] = track === 'video' ? reflowVideoTrack(list) : list;
  return next;
}

export function cycleClipVolume(
  state: TimelineState,
  track: TrackKind,
  clipId: string,
): TimelineState {
  const next = cloneTimeline(state);
  next[track] = next[track].map((c) => {
    if (c.id !== clipId) return c;
    const curIdx = VOLUME_CYCLE.indexOf(c.volume);
    const nextVol = VOLUME_CYCLE[(curIdx + 1) % VOLUME_CYCLE.length];
    return { ...c, volume: nextVol };
  });
  return next;
}

export function trimClip(
  state: TimelineState,
  track: TrackKind,
  clipId: string,
  side: 'left' | 'right',
  deltaSec: number,
): TimelineState {
  const next = cloneTimeline(state);
  const list = next[track].map((c) => {
    if (c.id !== clipId) return c;
    const speed = c.speed > 0 ? c.speed : 1;
    if (side === 'left') {
      const nextIn = Math.max(
        0,
        Math.min(c.srcOut - MIN_CLIP_DURATION * speed, c.srcIn + deltaSec * speed),
      );
      return {
        ...c,
        srcIn: nextIn,
        start: Math.max(0, c.start + (nextIn - c.srcIn) / speed),
      };
    }
    const maxCap = c.maxDur > 0 ? c.maxDur : 60;
    const nextOut = Math.max(
      c.srcIn + MIN_CLIP_DURATION * speed,
      Math.min(maxCap, c.srcOut + deltaSec * speed),
    );
    return { ...c, srcOut: nextOut };
  });
  next[track] = track === 'video' ? reflowVideoTrack(list) : list;
  return next;
}

export function moveClip(
  state: TimelineState,
  track: TrackKind,
  clipId: string,
  newStart: number,
): TimelineState {
  const next = cloneTimeline(state);
  const list = next[track].map((c) =>
    c.id === clipId ? { ...c, start: Math.max(0, newStart) } : c,
  );
  next[track] = track === 'video' ? reflowVideoTrack(list) : list;
  return next;
}

export function moveClipBetweenTracks(
  state: TimelineState,
  fromTrack: 'video' | 'temp',
  toTrack: 'video' | 'temp',
  clipId: string,
  newStart: number,
): TimelineState {
  if (fromTrack === toTrack) {
    return moveClip(state, fromTrack, clipId, newStart);
  }
  const sourceList = state[fromTrack];
  const clip = sourceList.find((c) => c.id === clipId);
  if (!clip) return state;
  const next = cloneTimeline(state);
  const remaining = next[fromTrack].filter((c) => c.id !== clipId);
  next[fromTrack] = fromTrack === 'video' ? reflowVideoTrack(remaining) : remaining;
  const movedClip: EditorClip = {
    ...clip,
    type: toTrack,
    start: Math.max(0, newStart),
  };
  if (toTrack === 'video') {
    const ordered = [...next.video, movedClip].sort(
      (a, b) => a.start - b.start || (a.id === clipId ? -1 : b.id === clipId ? 1 : 0),
    );
    next.video = reflowVideoTrack(ordered);
  } else {
    next.temp = [...next.temp, movedClip];
  }
  return next;
}

export function reorderVideoClip(
  state: TimelineState,
  clipId: string,
): TimelineState {
  if (state.video.length < 2) return state;
  const next = cloneTimeline(state);
  const idx = next.video.findIndex((c) => c.id === clipId);
  if (idx < 0) return state;
  const targetIdx = (idx + 1) % next.video.length;
  const [moved] = next.video.splice(idx, 1);
  next.video.splice(targetIdx, 0, moved);
  let cursor = 0;
  next.video = next.video.map((c) => {
    const out = { ...c, start: Math.round(cursor * 1000) / 1000 };
    cursor += clipDuration(out);
    return out;
  });
  return next;
}

export function replaceClipSource(
  state: TimelineState,
  track: TrackKind,
  clipId: string,
  replacement: Pick<EditorClip, 'srcId' | 'label' | 'color' | 'sourceUrl' | 'isLocalFile' | 'thumbnailUrl' | 'maxDur'>,
): TimelineState {
  const next = cloneTimeline(state);
  const list = next[track].map((c) =>
    c.id === clipId
      ? {
          ...c,
          ...replacement,
          srcIn: 0,
          srcOut: Math.max(MIN_CLIP_DURATION, replacement.maxDur),
        }
      : c,
  );
  next[track] = track === 'video' ? reflowVideoTrack(list) : list;
  return next;
}

export function formatTimeMMSS(sec: number): string {
  const s = Math.max(0, Math.floor(sec));
  return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;
}
