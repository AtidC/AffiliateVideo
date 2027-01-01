import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { Icon } from '../../shared/ui';
import { listVideos, type VideoItem } from '../videos/videosRepository';
import { exportEditedVideo, triggerBlobDownload } from './editorRepository';
import {
  addClipToTrack,
  clipDuration,
  cloneTimeline,
  cycleClipSpeed,
  cycleClipVolume,
  deleteClip,
  emptyTimeline,
  formatTimeMMSS,
  moveClip,
  moveClipBetweenTracks,
  reorderVideoClip,
  replaceClipSource,
  splitClipAt,
  totalTimelineDuration,
  trimClip,
  type EditorClip,
  type TimelineState,
  type TrackKind,
} from './timelineModel';
import { startVoiceRecording, type VoiceRecorderHandle } from './voiceRecorder';

interface InitialVideoPayload {
  id: string;
  url: string;
  label: string;
  durationSeconds: number;
  thumbnailUrl?: string;
}

interface EditorLibraryAsset {
  id: string;
  kind: 'video' | 'voice' | 'music';
  label: string;
  url: string;
  duration: number;
  thumbnailUrl?: string;
  isLocalFile?: boolean;
  color: string;
}

type SheetKind = null | 'library' | 'voice' | 'export';

const PPS = 44; // pixels per second on timeline
const VIDEO_COLORS = [
  'linear-gradient(155deg,#ff8008,#5d2c0a)',
  'linear-gradient(155deg,#e65c00,#3a1e12)',
  'linear-gradient(155deg,#2c5364,#0f2027)',
  'linear-gradient(155deg,#4568dc,#1b1f3b)',
  'linear-gradient(155deg,#c99700,#2a210c)',
];

function probeMediaDuration(url: string, kind: 'video' | 'audio'): Promise<number> {
  return new Promise((resolve) => {
    const el = document.createElement(kind);
    el.preload = 'metadata';
    const done = (val: number) => {
      el.removeAttribute('src');
      el.load();
      resolve(Number.isFinite(val) && val > 0 ? Math.round(val * 10) / 10 : 5);
    };
    el.onloadedmetadata = () => done(el.duration);
    el.onerror = () => done(5);
    el.src = url;
  });
}

function buildInitialTimeline(items: InitialVideoPayload[]): TimelineState {
  let tl = emptyTimeline();
  items.forEach((v, idx) => {
    const dur = Math.max(1, v.durationSeconds || 10);
    tl = addClipToTrack(tl, 'video', {
      id: `init-${v.id}-${idx}`,
      srcId: v.id,
      type: 'video',
      start: 9999,
      srcIn: 0,
      srcOut: dur,
      speed: 1,
      volume: 100,
      label: v.label || `Video ${idx + 1}`,
      color: VIDEO_COLORS[idx % VIDEO_COLORS.length],
      sourceUrl: v.url,
      thumbnailUrl: v.thumbnailUrl,
      maxDur: dur,
    });
  });
  return tl;
}

export function VideoEditorScreen() {
  const navigate = useNavigate();
  const location = useLocation();
  const initialVideos = useMemo<InitialVideoPayload[]>(() => {
    const state = location.state as { initialVideos?: InitialVideoPayload[] } | null;
    return Array.isArray(state?.initialVideos) ? state.initialVideos : [];
  }, [location.state]);

  const [timeline, setTimeline] = useState<TimelineState>(() =>
    buildInitialTimeline(initialVideos),
  );
  const [undoStack, setUndoStack] = useState<TimelineState[]>([]);
  const [redoStack, setRedoStack] = useState<TimelineState[]>([]);
  const [selected, setSelected] = useState<{ track: TrackKind; id: string } | null>(null);
  const [originalSound, setOriginalSound] = useState(true);
  const [playhead, setPlayhead] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [resolution, setResolution] = useState<'480p' | '720p'>('720p');
  const [sheet, setSheet] = useState<SheetKind>(null);
  const [sheetLibTab, setSheetLibTab] = useState<'video' | 'audio'>('video');
  const [preferredVideoTrack, setPreferredVideoTrack] = useState<'video' | 'temp'>('video');
  const [preferredAudioTrack, setPreferredAudioTrack] = useState<'voice' | 'music'>('voice');
  const [replaceTarget, setReplaceTarget] = useState<{ track: TrackKind; id: string } | null>(null);
  const [remoteVideos, setRemoteVideos] = useState<VideoItem[]>([]);
  const [localAssets, setLocalAssets] = useState<EditorLibraryAsset[]>([]);
  const [toast, setToast] = useState<{ msg: string; err?: boolean } | null>(null);
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState<string | null>(null);

  // Voice-over recording state
  const [countdownOn, setCountdownOn] = useState(false);
  const [countdownVal, setCountdownVal] = useState<number | null>(null);
  const [recording, setRecording] = useState(false);
  const [recSec, setRecSec] = useState(0);
  const [recLevels, setRecLevels] = useState<number[]>(() => Array(20).fill(0.15));
  const recorderRef = useRef<VoiceRecorderHandle | null>(null);
  const recTimerRef = useRef<number | null>(null);
  const recStartRef = useRef(0);

  const seqRef = useRef(100);
  const localFilesRef = useRef<Map<string, Blob>>(new Map());
  const localVideoInputRef = useRef<HTMLInputElement | null>(null);
  const localAudioInputRef = useRef<HTMLInputElement | null>(null);
  const tlScrollRef = useRef<HTMLDivElement | null>(null);
  const previewVideoRef = useRef<HTMLVideoElement | null>(null);
  const audioElsRef = useRef<Map<string, HTMLAudioElement>>(new Map());
  const ignoreScrollRef = useRef(false);
  const playheadRef = useRef(playhead);
  playheadRef.current = playhead;
  const timelineRef = useRef(timeline);
  timelineRef.current = timeline;
  const toastTimerRef = useRef<number | null>(null);
  const [scrollHalfWidth, setScrollHalfWidth] = useState(195);

  const showToast = useCallback((msg: string, err = false) => {
    setToast({ msg, err });
    if (toastTimerRef.current) window.clearTimeout(toastTimerRef.current);
    toastTimerRef.current = window.setTimeout(() => setToast(null), 2200);
  }, []);

  const commitTimeline = useCallback((next: TimelineState) => {
    setUndoStack((prev) => [...prev.slice(-39), cloneTimeline(timelineRef.current)]);
    setRedoStack([]);
    setTimeline(next);
  }, []);

  // Load user's generated videos for the Library sheet
  useEffect(() => {
    const controller = new AbortController();
    void listVideos(undefined, controller.signal)
      .then((res) => {
        setRemoteVideos(res.videos.filter((v) => Boolean(v.videoUrl) && !v.expired));
      })
      .catch(() => {
        // Non-blocking: local imports still work.
      });
    return () => controller.abort();
  }, []);

  // Keep timeline center origin matched to scroll viewport width
  useEffect(() => {
    const el = tlScrollRef.current;
    if (!el) return;
    const update = () => setScrollHalfWidth(Math.max(120, el.clientWidth / 2));
    update();
    if (typeof ResizeObserver !== 'undefined') {
      const ro = new ResizeObserver(update);
      ro.observe(el);
      return () => ro.disconnect();
    }
    window.addEventListener('resize', update);
    return () => window.removeEventListener('resize', update);
  }, []);

  // Cleanup object URLs & recorder on unmount
  useEffect(() => {
    return () => {
      recorderRef.current?.cancel();
      if (recTimerRef.current) window.clearInterval(recTimerRef.current);
      if (toastTimerRef.current) window.clearTimeout(toastTimerRef.current);
    };
  }, []);

  const totalDur = useMemo(() => totalTimelineDuration(timeline), [timeline]);

  const activeVideoClip = useMemo(
    () =>
      timeline.video.find(
        (c) => playhead >= c.start && playhead < c.start + clipDuration(c),
      ) ?? timeline.video[timeline.video.length - 1] ?? null,
    [timeline.video, playhead],
  );

  const selectedClipObj = useMemo(() => {
    if (!selected) return null;
    return timeline[selected.track].find((c) => c.id === selected.id) ?? null;
  }, [selected, timeline]);

  // Sync preview <video> element with playhead
  useEffect(() => {
    const vid = previewVideoRef.current;
    if (!vid || !activeVideoClip) return;
    const targetTime = Math.max(
      activeVideoClip.srcIn,
      Math.min(
        activeVideoClip.srcOut,
        activeVideoClip.srcIn + (playhead - activeVideoClip.start) * activeVideoClip.speed,
      ),
    );
    if (vid.getAttribute('data-clip-src') !== activeVideoClip.sourceUrl) {
      vid.setAttribute('data-clip-src', activeVideoClip.sourceUrl);
      vid.src = activeVideoClip.sourceUrl;
    }
    vid.playbackRate = activeVideoClip.speed || 1;
    vid.muted = !originalSound || activeVideoClip.volume === 0;
    vid.volume = Math.min(1, Math.max(0, activeVideoClip.volume / 100));
    if (playing) {
      if (Math.abs(vid.currentTime - targetTime) > 0.35) {
        try {
          vid.currentTime = targetTime;
        } catch {
          // Wait until metadata ready
        }
      }
      if (vid.paused) void vid.play().catch(() => {});
    } else {
      if (!vid.paused) vid.pause();
      if (Math.abs(vid.currentTime - targetTime) > 0.08) {
        try {
          vid.currentTime = targetTime;
        } catch {
          // ignore before loaded
        }
      }
    }
  }, [activeVideoClip, playhead, playing, originalSound]);

  // Sync active audio clips (voice + music) with playhead
  useEffect(() => {
    const allAudio = [...timeline.voice, ...timeline.music];
    for (const clip of allAudio) {
      let audio = audioElsRef.current.get(clip.id);
      if (!audio) {
        audio = new Audio(clip.sourceUrl);
        audio.preload = 'auto';
        audioElsRef.current.set(clip.id, audio);
      }
      audio.volume = Math.min(1, Math.max(0, clip.volume / 100));
      const end = clip.start + clipDuration(clip);
      const inRange = playhead >= clip.start && playhead < end;
      if (playing && inRange) {
        const target = clip.srcIn + (playhead - clip.start) * clip.speed;
        if (Math.abs(audio.currentTime - target) > 0.3) {
          try {
            audio.currentTime = target;
          } catch {
            // ignore
          }
        }
        if (audio.paused) void audio.play().catch(() => {});
      } else if (!audio.paused) {
        audio.pause();
      }
    }
    const validIds = new Set(allAudio.map((c) => c.id));
    for (const [id, el] of audioElsRef.current.entries()) {
      if (!validIds.has(id)) {
        el.pause();
        audioElsRef.current.delete(id);
      }
    }
  }, [timeline.voice, timeline.music, playhead, playing]);

  // Playback clock
  useEffect(() => {
    if (!playing) return;
    let raf = 0;
    let last = performance.now();
    const tick = (now: number) => {
      const dt = (now - last) / 1000;
      last = now;
      const next = playheadRef.current + dt;
      const maxDur = totalTimelineDuration(timelineRef.current, 1);
      if (next >= maxDur) {
        setPlayhead(maxDur);
        setPlaying(false);
        return;
      }
      setPlayhead(next);
      if (tlScrollRef.current) {
        ignoreScrollRef.current = true;
        tlScrollRef.current.scrollLeft = next * PPS;
        ignoreScrollRef.current = false;
      }
      raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [playing]);

  function handleTimelineScroll(e: React.UIEvent<HTMLDivElement>) {
    if (ignoreScrollRef.current || playing) return;
    const sec = Math.max(0, Math.min(totalDur, e.currentTarget.scrollLeft / PPS));
    setPlayhead(sec);
  }

  function handleUndo() {
    if (undoStack.length === 0) return;
    const prev = undoStack[undoStack.length - 1];
    setRedoStack((r) => [...r, cloneTimeline(timeline)]);
    setUndoStack((u) => u.slice(0, -1));
    setTimeline(prev);
    setSelected(null);
    showToast('Undo แล้ว');
  }

  function handleRedo() {
    if (redoStack.length === 0) return;
    const next = redoStack[redoStack.length - 1];
    setUndoStack((u) => [...u, cloneTimeline(timeline)]);
    setRedoStack((r) => r.slice(0, -1));
    setTimeline(next);
    setSelected(null);
    showToast('Redo แล้ว');
  }

  function handleToolAction(tool: string) {
    if (!selected || !selectedClipObj) return;
    if (tool === 'split') {
      const next = splitClipAt(
        timeline,
        selected.track,
        selected.id,
        playhead,
        `c-${++seqRef.current}`,
      );
      if (!next) {
        showToast('เลื่อนเส้น playhead มากลาง clip ก่อนแยก', true);
        return;
      }
      commitTimeline(next);
      showToast('แยก clip แล้ว');
    } else if (tool === 'delete') {
      commitTimeline(deleteClip(timeline, selected.track, selected.id));
      setSelected(null);
      showToast('ลบ clip แล้ว');
    } else if (tool === 'speed') {
      const next = cycleClipSpeed(timeline, selected.track, selected.id);
      const updated = next[selected.track].find((c) => c.id === selected.id);
      commitTimeline(next);
      if (updated) showToast(`ความเร็ว ${updated.speed}x`);
    } else if (tool === 'volume') {
      const next = cycleClipVolume(timeline, selected.track, selected.id);
      const updated = next[selected.track].find((c) => c.id === selected.id);
      commitTimeline(next);
      if (updated) showToast(`ระดับเสียง ${updated.volume}%`);
    } else if (tool === 'replace') {
      setReplaceTarget({ ...selected });
      setSheetLibTab(selected.track === 'video' || selected.track === 'temp' ? 'video' : 'audio');
      setSheet('library');
    } else if (tool === 'order' && selected.track === 'video') {
      commitTimeline(reorderVideoClip(timeline, selected.id));
      showToast('สลับลำดับ clip แล้ว');
    }
  }

  function insertAssetIntoTrack(
    asset: EditorLibraryAsset,
    targetTrack: TrackKind,
    atSec?: number,
  ) {
    if (replaceTarget) {
      const next = replaceClipSource(timeline, replaceTarget.track, replaceTarget.id, {
        srcId: asset.id,
        label: asset.label,
        color: asset.color,
        sourceUrl: asset.url,
        isLocalFile: asset.isLocalFile,
        thumbnailUrl: asset.thumbnailUrl,
        maxDur: asset.duration,
      });
      commitTimeline(next);
      setReplaceTarget(null);
      setSheet(null);
      showToast('แทนที่ clip แล้ว');
      return;
    }

    const id = `c-${++seqRef.current}`;
    const list = timeline[targetTrack];
    const defaultStart =
      atSec !== undefined
        ? atSec
        : targetTrack === 'video'
          ? list.reduce((m, c) => Math.max(m, c.start + clipDuration(c)), 0)
          : playhead;
    const clip: EditorClip = {
      id,
      srcId: asset.id,
      type: targetTrack,
      start: Math.max(0, defaultStart),
      srcIn: 0,
      srcOut: Math.max(0.5, asset.duration),
      speed: 1,
      volume: targetTrack === 'music' ? 50 : 100,
      label: asset.label,
      color: asset.color,
      sourceUrl: asset.url,
      isLocalFile: asset.isLocalFile,
      thumbnailUrl: asset.thumbnailUrl,
      maxDur: Math.max(0.5, asset.duration),
    };
    commitTimeline(addClipToTrack(timeline, targetTrack, clip));
    setSelected({ track: targetTrack, id });
    setSheet(null);
    showToast(
      `เพิ่มลงแทร็ก${
        targetTrack === 'video'
          ? 'วิดีโอ'
          : targetTrack === 'temp'
            ? 'พักคลิป'
            : targetTrack === 'voice'
              ? 'พากย์เสียง'
              : 'เพลง'
      }แล้ว`,
    );
  }

  async function handleLocalVideoImport(files: FileList | null) {
    if (localVideoInputRef.current) localVideoInputRef.current.value = '';
    if (!files || files.length === 0) return;
    const added: EditorLibraryAsset[] = [];
    for (const file of Array.from(files)) {
      const url = URL.createObjectURL(file);
      const dur = await probeMediaDuration(url, 'video');
      localFilesRef.current.set(url, file);
      added.push({
        id: `lv-${++seqRef.current}`,
        kind: 'video',
        label: file.name.replace(/\.[^.]+$/, ''),
        url,
        duration: dur,
        isLocalFile: true,
        color: VIDEO_COLORS[seqRef.current % VIDEO_COLORS.length],
      });
    }
    setLocalAssets((prev) => [...added, ...prev]);
    if (added.length > 0 && sheet === 'library') {
      insertAssetIntoTrack(added[0], preferredVideoTrack);
    }
  }

  async function handleLocalAudioImport(files: FileList | null) {
    if (localAudioInputRef.current) localAudioInputRef.current.value = '';
    if (!files || files.length === 0) return;
    const added: EditorLibraryAsset[] = [];
    for (const file of Array.from(files)) {
      const url = URL.createObjectURL(file);
      const dur = await probeMediaDuration(url, 'audio');
      localFilesRef.current.set(url, file);
      added.push({
        id: `la-${++seqRef.current}`,
        kind: preferredAudioTrack,
        label: file.name.replace(/\.[^.]+$/, ''),
        url,
        duration: dur,
        isLocalFile: true,
        color: preferredAudioTrack === 'music' ? '#9B51E0' : '#2F80ED',
      });
    }
    setLocalAssets((prev) => [...added, ...prev]);
    if (added.length > 0) {
      insertAssetIntoTrack(added[0], preferredAudioTrack, playhead);
    }
  }

  // Pointer drag-and-drop from Library sheet directly onto Timeline tracks
  function handleSheetAssetPointerDown(
    e: React.PointerEvent<HTMLButtonElement>,
    asset: EditorLibraryAsset,
  ) {
    const startX = e.clientX;
    const startY = e.clientY;
    let dragging = false;
    let ghost: HTMLDivElement | null = null;
    let hoveredRow: HTMLElement | null = null;

    const clearHover = () => {
      document.querySelectorAll('.ed-row').forEach((r) => {
        r.classList.remove('drop-ok', 'drop-bad');
      });
      hoveredRow = null;
    };

    const isCompatible = (tk: string) =>
      (asset.kind === 'video' && (tk === 'video' || tk === 'temp')) ||
      (asset.kind !== 'video' && (tk === 'voice' || tk === 'music'));

    const onMove = (ev: PointerEvent) => {
      if (!dragging && Math.hypot(ev.clientX - startX, ev.clientY - startY) > 10) {
        dragging = true;
        const backdrop = document.querySelector('.ed-sheet-backdrop') as HTMLElement | null;
        const box = document.querySelector('.ed-sheet') as HTMLElement | null;
        if (backdrop) backdrop.style.background = 'rgba(0,0,0,0.12)';
        if (box) box.style.opacity = '0.28';
        ghost = document.createElement('div');
        ghost.className = 'ed-drag-ghost';
        ghost.style.background = asset.color;
        ghost.textContent = asset.label;
        document.body.appendChild(ghost);
      }
      if (!dragging || !ghost) return;
      ghost.style.left = `${ev.clientX}px`;
      ghost.style.top = `${ev.clientY}px`;
      clearHover();
      document.querySelectorAll('.ed-row').forEach((node) => {
        const el = node as HTMLElement;
        const rect = el.getBoundingClientRect();
        if (ev.clientY >= rect.top && ev.clientY <= rect.bottom && ev.clientX >= rect.left && ev.clientX <= rect.right) {
          hoveredRow = el;
          const tk = el.dataset.track ?? '';
          el.classList.add(isCompatible(tk) ? 'drop-ok' : 'drop-bad');
        }
      });
    };

    const onUp = (ev: PointerEvent) => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      const backdrop = document.querySelector('.ed-sheet-backdrop') as HTMLElement | null;
      const box = document.querySelector('.ed-sheet') as HTMLElement | null;
      if (backdrop) backdrop.style.background = '';
      if (box) box.style.opacity = '';
      if (ghost) ghost.remove();

      if (!dragging) {
        const targetTrack: TrackKind = replaceTarget
          ? replaceTarget.track
          : asset.kind === 'video'
            ? preferredVideoTrack
            : preferredAudioTrack;
        insertAssetIntoTrack(asset, targetTrack);
        return;
      }

      if (hoveredRow) {
        const tk = (hoveredRow.dataset.track ?? '') as TrackKind;
        if (!isCompatible(tk)) {
          window.setTimeout(clearHover, 300);
          showToast(
            asset.kind === 'video'
              ? 'วางวิดีโอในแทร็กวิดีโอหรือพักคลิปเท่านั้น'
              : tk === 'temp'
                ? 'วางได้เฉพาะวิดีโอในช่องพักคลิป'
                : 'วางได้เฉพาะเสียงในแทร็กนี้',
            true,
          );
          return;
        }
        const scrollEl = tlScrollRef.current;
        const scrollRect = scrollEl?.getBoundingClientRect();
        const relX = scrollEl && scrollRect
          ? ev.clientX - scrollRect.left + scrollEl.scrollLeft - scrollHalfWidth
          : 0;
        clearHover();
        insertAssetIntoTrack(asset, tk, Math.max(0, relX / PPS));
      } else {
        clearHover();
      }
    };

    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  }

  // Timeline clip drag (reorder / reposition / move video <-> temp) & trim handles
  function handleClipPointerDown(
    e: React.PointerEvent<HTMLDivElement>,
    track: TrackKind,
    clip: EditorClip,
  ) {
    e.stopPropagation();
    setSelected({ track, id: clip.id });
    const trimSide = (e.target as HTMLElement).dataset.trim as 'left' | 'right' | undefined;
    const startX = e.clientX;
    const baseState = cloneTimeline(timeline);
    let moved = false;
    let latestState = baseState;
    let dropTargetTrack: 'video' | 'temp' | null = null;
    let latestDt = 0;

    const clearHover = () => {
      document.querySelectorAll('.ed-row').forEach((r) => r.classList.remove('drop-ok'));
    };

    const onMove = (ev: PointerEvent) => {
      const dx = ev.clientX - startX;
      if (Math.abs(dx) > 4) moved = true;
      if (!moved) return;
      const dt = dx / PPS;
      latestDt = dt;
      if (trimSide) {
        latestState = trimClip(baseState, track, clip.id, trimSide, dt);
      } else {
        latestState = moveClip(baseState, track, clip.id, clip.start + dt);
        clearHover();
        dropTargetTrack = null;
        if (track === 'video' || track === 'temp') {
          const otherTrack: 'video' | 'temp' = track === 'video' ? 'temp' : 'video';
          const otherRow = document.querySelector(`.ed-row[data-track="${otherTrack}"]`) as HTMLElement | null;
          if (otherRow) {
            const rect = otherRow.getBoundingClientRect();
            if (ev.clientY >= rect.top && ev.clientY <= rect.bottom) {
              otherRow.classList.add('drop-ok');
              dropTargetTrack = otherTrack;
            }
          }
        }
      }
      setTimeline(latestState);
    };

    const onUp = () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      clearHover();
      if (!moved) return;
      if (
        !trimSide &&
        dropTargetTrack &&
        (track === 'video' || track === 'temp') &&
        dropTargetTrack !== track
      ) {
        const movedState = moveClipBetweenTracks(
          baseState,
          track,
          dropTargetTrack,
          clip.id,
          Math.max(0, clip.start + latestDt),
        );
        setUndoStack((u) => [...u.slice(-39), baseState]);
        setRedoStack([]);
        setTimeline(movedState);
        setSelected({ track: dropTargetTrack, id: clip.id });
        showToast(
          dropTargetTrack === 'temp'
            ? 'ย้ายคลิปไปพักไว้แล้ว'
            : 'ย้ายคลิปเข้าแทร็กวิดีโอแล้ว',
        );
        return;
      }
      setUndoStack((u) => [...u.slice(-39), baseState]);
      setRedoStack([]);
    };

    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
  }

  // Hold-to-record real Voice-Over
  async function beginHoldRecord() {
    if (recording || countdownVal !== null) return;
    if (countdownOn) {
      for (let i = 3; i >= 1; i--) {
        setCountdownVal(i);
        await new Promise((r) => window.setTimeout(r, 700));
      }
      setCountdownVal(null);
    }
    try {
      const handle = await startVoiceRecording((level) => {
        setRecLevels((prev) => [...prev.slice(1), Math.max(0.12, level)]);
      });
      recorderRef.current = handle;
      recStartRef.current = performance.now();
      setRecording(true);
      setRecSec(0);
      recTimerRef.current = window.setInterval(() => {
        setRecSec((performance.now() - recStartRef.current) / 1000);
      }, 100);
    } catch (err) {
      showToast(
        err instanceof Error ? err.message : 'เปิดไมโครโฟนไม่สำเร็จ',
        true,
      );
    }
  }

  async function endHoldRecord() {
    if (!recorderRef.current) return;
    const handle = recorderRef.current;
    recorderRef.current = null;
    if (recTimerRef.current) {
      window.clearInterval(recTimerRef.current);
      recTimerRef.current = null;
    }
    setRecording(false);
    try {
      const rec = await handle.stop();
      localFilesRef.current.set(rec.url, rec.blob);
      const id = `vo-${++seqRef.current}`;
      commitTimeline(
        addClipToTrack(timelineRef.current, 'voice', {
          id,
          srcId: id,
          type: 'voice',
          start: playheadRef.current,
          srcIn: 0,
          srcOut: Math.max(0.8, rec.durationSec),
          speed: 1,
          volume: 100,
          label: `พากย์ (${rec.durationSec.toFixed(1)}s)`,
          color: '#2F80ED',
          sourceUrl: rec.url,
          isLocalFile: true,
          maxDur: Math.max(0.8, rec.durationSec),
        }),
      );
      setSheet(null);
      showToast(`เพิ่มเสียงพากย์ ${rec.durationSec.toFixed(1)}s แล้ว`);
    } catch (err) {
      showToast(err instanceof Error ? err.message : 'อัดเสียงไม่สำเร็จ', true);
    }
  }

  async function handleExport() {
    if (timeline.video.length === 0) {
      setExportError('กรุณาเพิ่มวิดีโออย่างน้อย 1 clip ก่อน Export');
      return;
    }
    setExporting(true);
    setExportError(null);
    try {
      const blob = await exportEditedVideo({
        resolution,
        originalSound,
        timeline,
        localFiles: localFilesRef.current,
      });
      triggerBlobDownload(blob, `affiliatevideo-${resolution}-${Date.now()}.mp4`);
      setSheet(null);
      showToast(`Export ${resolution} สำเร็จ`);
    } catch (err) {
      setExportError(err instanceof Error ? err.message : 'Export ไม่สำเร็จ');
    } finally {
      setExporting(false);
    }
  }

  const libraryVideos: EditorLibraryAsset[] = useMemo(() => {
    const localV = localAssets.filter((a) => a.kind === 'video');
    const remV: EditorLibraryAsset[] = remoteVideos.map((v, i) => ({
      id: v.id,
      kind: 'video',
      label: v.projectTitle || `Video ${i + 1}`,
      url: v.videoUrl,
      duration: v.durationSeconds > 0 ? v.durationSeconds : 15,
      thumbnailUrl: v.thumbnailUrl,
      color: VIDEO_COLORS[i % VIDEO_COLORS.length],
    }));
    return [...localV, ...remV];
  }, [localAssets, remoteVideos]);

  const libraryAudios: EditorLibraryAsset[] = useMemo(
    () => localAssets.filter((a) => a.kind !== 'video'),
    [localAssets],
  );

  const canvasWidth = scrollHalfWidth * 2 + totalDur * PPS + 120;
  const videoEnd = timeline.video.reduce((m, c) => Math.max(m, c.start + clipDuration(c)), 0);
  const tempEnd = timeline.temp.reduce((m, c) => Math.max(m, c.start + clipDuration(c)), 0);

  return (
    <div className="ed-page">
      <input
        ref={localVideoInputRef}
        type="file"
        accept="video/mp4,video/webm,video/quicktime"
        multiple
        hidden
        onChange={(e) => void handleLocalVideoImport(e.target.files)}
      />
      <input
        ref={localAudioInputRef}
        type="file"
        accept="audio/*,.mp3,.wav,.m4a,.ogg,.webm"
        multiple
        hidden
        onChange={(e) => void handleLocalAudioImport(e.target.files)}
      />

      {/* Top Bar */}
      <header className="ed-topbar">
        <button type="button" className="ed-pill" onClick={() => navigate('/videos')}>
          ยกเลิก
        </button>
        <button
          type="button"
          className="ed-res-btn"
          onClick={() => setResolution((r) => (r === '720p' ? '480p' : '720p'))}
        >
          <span>{resolution}</span>
          <Icon name="chevronDown" size={14} />
        </button>
        <button
          type="button"
          className="ed-pill ed-pill--primary"
          onClick={() => {
            setExportError(null);
            setSheet('export');
          }}
        >
          Export
        </button>
      </header>

      {/* 9:16 Live Preview */}
      <div className="ed-preview-wrap">
        <div
          className="ed-preview"
          style={activeVideoClip ? { background: activeVideoClip.color } : undefined}
        >
          {activeVideoClip ? (
            <video
              ref={previewVideoRef}
              playsInline
              preload="auto"
              poster={activeVideoClip.thumbnailUrl || undefined}
              className="ed-preview__video"
            />
          ) : (
            <button
              type="button"
              className="ed-preview__empty"
              onClick={() => {
                setReplaceTarget(null);
                setPreferredVideoTrack('video');
                setSheetLibTab('video');
                setSheet('library');
              }}
            >
              <Icon name="plusCircle" size={28} />
              <span>แตะ + เพื่อเพิ่มวิดีโอ</span>
            </button>
          )}
        </div>
      </div>

      {/* Transport Bar */}
      <div className="ed-transport">
        <div className="ed-timecode tabular-nums">
          <strong>{formatTimeMMSS(playhead)}</strong>{' '}
          <span>/ {formatTimeMMSS(totalDur)}</span>
        </div>
        <button
          type="button"
          className="ed-play-btn"
          aria-label={playing ? 'หยุด' : 'เล่น'}
          onClick={() => {
            if (!playing && playhead >= totalDur - 0.05) setPlayhead(0);
            setPlaying((p) => !p);
          }}
        >
          <Icon name={playing ? 'pause' : 'play'} size={24} />
        </button>
        <div className="ed-undo-group">
          <button
            type="button"
            className="ed-icon-btn"
            aria-label="Undo"
            disabled={undoStack.length === 0}
            onClick={handleUndo}
          >
            <Icon name="undo" size={18} />
          </button>
          <button
            type="button"
            className="ed-icon-btn"
            aria-label="Redo"
            disabled={redoStack.length === 0}
            onClick={handleRedo}
          >
            <Icon name="redo" size={18} />
          </button>
        </div>
      </div>

      {/* Contextual Clip Tools */}
      <div className="ed-clip-tools">
        {(
          [
            { key: 'split', icon: 'split', label: 'แยก' },
            { key: 'delete', icon: 'trash', label: 'ลบ' },
            { key: 'speed', icon: 'speed', label: 'ความเร็ว' },
            { key: 'volume', icon: 'volume', label: 'เสียงดัง' },
            { key: 'replace', icon: 'replace', label: 'แทนที่' },
            { key: 'order', icon: 'order', label: 'ลำดับ' },
          ] as const
        ).map((t) => {
          const disabled =
            !selectedClipObj ||
            (t.key === 'order' && selectedClipObj.type !== 'video');
          return (
            <button
              key={t.key}
              type="button"
              className="ed-ctool"
              disabled={disabled}
              onClick={() => handleToolAction(t.key)}
            >
              <Icon name={t.icon} size={18} />
              <span>{t.label}</span>
            </button>
          );
        })}
      </div>

      {/* Multi-Track Timeline */}
      <div className="ed-timeline">
        <div className="ed-playhead" aria-hidden="true" />
        <div
          className="ed-tl-scroll"
          ref={tlScrollRef}
          onScroll={handleTimelineScroll}
        >
          <div className="ed-tl-canvas" style={{ width: canvasWidth }}>
            <div className="ed-ruler">
              {Array.from({ length: totalDur + 1 }, (_, sec) => (
                <span
                  key={sec}
                  className={sec % 2 === 0 ? 'ed-ruler-tick tabular-nums' : 'ed-ruler-dot'}
                  style={{ left: scrollHalfWidth + sec * PPS }}
                >
                  {sec % 2 === 0 ? formatTimeMMSS(sec) : ''}
                </span>
              ))}
            </div>

            <div className="ed-rows">
              {/* Video Track */}
              <div
                className="ed-row ed-row--video"
                data-track="video"
                onPointerDown={() => setSelected(null)}
              >
                <div className="ed-lead" style={{ left: scrollHalfWidth - 66 }}>
                  <button
                    type="button"
                    className={`ed-lead-chip${originalSound ? ' on' : ' off'}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      setOriginalSound((v) => !v);
                    }}
                  >
                    <Icon name={originalSound ? 'volume' : 'volumeOff'} size={14} />
                    <span>เสียงต้นฉบับ</span>
                  </button>
                </div>
                {timeline.video.map((c) => {
                  const dur = clipDuration(c);
                  const isSel = selected?.track === 'video' && selected.id === c.id;
                  return (
                    <div
                      key={c.id}
                      className={`ed-clip${isSel ? ' selected' : ''}`}
                      style={{
                        left: scrollHalfWidth + c.start * PPS,
                        width: Math.max(24, dur * PPS),
                        background: c.thumbnailUrl
                          ? `linear-gradient(rgba(0,0,0,0.28), rgba(0,0,0,0.5)), url(${c.thumbnailUrl}) center/cover`
                          : c.color,
                      }}
                      onPointerDown={(e) => handleClipPointerDown(e, 'video', c)}
                    >
                      <span className="ed-trim left" data-trim="left" />
                      <div className="ed-clip__inner">
                        <span className="ed-clip__name">{c.label}</span>
                        <span className="ed-clip__meta tabular-nums">
                          <span>{dur.toFixed(1)}s</span>
                          {c.speed !== 1 && <span>{c.speed}x</span>}
                        </span>
                      </div>
                      <span className="ed-trim right" data-trim="right" />
                    </div>
                  );
                })}
                <button
                  type="button"
                  className="ed-add-btn"
                  style={{ left: scrollHalfWidth + videoEnd * PPS + 8 }}
                  aria-label="เพิ่มวิดีโอ"
                  onPointerDown={(e) => e.stopPropagation()}
                  onClick={() => {
                    setReplaceTarget(null);
                    setPreferredVideoTrack('video');
                    setSheetLibTab('video');
                    setSheet('library');
                  }}
                >
                  +
                </button>
              </div>

              {/* Temp Staging Slot (under main Video Track) */}
              <div
                className="ed-row ed-row--temp"
                data-track="temp"
                onPointerDown={() => setSelected(null)}
              >
                <div className="ed-lead" style={{ left: scrollHalfWidth - 66 }}>
                  <div className="ed-lead-chip ed-lead-chip--dashed">
                    <span>พักคลิป</span>
                  </div>
                </div>
                {timeline.temp.length === 0 ? (
                  <div className="ed-temp-empty" style={{ left: scrollHalfWidth }}>
                    ลากวิดีโอมาพักไว้ตรงนี้
                  </div>
                ) : (
                  timeline.temp.map((c) => {
                    const dur = clipDuration(c);
                    const isSel = selected?.track === 'temp' && selected.id === c.id;
                    return (
                      <div
                        key={c.id}
                        className={`ed-clip${isSel ? ' selected' : ''}`}
                        style={{
                          left: scrollHalfWidth + c.start * PPS,
                          width: Math.max(24, dur * PPS),
                          background: c.thumbnailUrl
                            ? `linear-gradient(rgba(0,0,0,0.28), rgba(0,0,0,0.5)), url(${c.thumbnailUrl}) center/cover`
                            : c.color,
                          opacity: 0.92,
                        }}
                        onPointerDown={(e) => handleClipPointerDown(e, 'temp', c)}
                      >
                        <span className="ed-trim left" data-trim="left" />
                        <div className="ed-clip__inner">
                          <span className="ed-clip__name">{c.label}</span>
                          <span className="ed-clip__meta tabular-nums">
                            <span>{dur.toFixed(1)}s</span>
                            {c.speed !== 1 && <span>{c.speed}x</span>}
                          </span>
                        </div>
                        <span className="ed-trim right" data-trim="right" />
                      </div>
                    );
                  })
                )}
                <button
                  type="button"
                  className="ed-add-btn small"
                  style={{
                    left:
                      timeline.temp.length === 0
                        ? scrollHalfWidth + 218
                        : scrollHalfWidth + tempEnd * PPS + 8,
                  }}
                  aria-label="เพิ่มวิดีโอลงช่องพักคลิป"
                  onPointerDown={(e) => e.stopPropagation()}
                  onClick={() => {
                    setReplaceTarget(null);
                    setPreferredVideoTrack('temp');
                    setSheetLibTab('video');
                    setSheet('library');
                  }}
                >
                  +
                </button>
              </div>

              {/* Voice Track */}
              {renderSimpleTrack({
                track: 'voice',
                label: 'พากย์',
                accent: 'var(--color-voice)',
                clips: timeline.voice,
                scrollHalfWidth,
                selected,
                onClipDown: handleClipPointerDown,
                onClearSelect: () => setSelected(null),
                onAdd: () => {
                  setPreferredAudioTrack('voice');
                  setSheet('voice');
                },
              })}

              {/* Music Track */}
              {renderSimpleTrack({
                track: 'music',
                label: 'เพลง',
                accent: 'var(--color-music)',
                clips: timeline.music,
                scrollHalfWidth,
                selected,
                onClipDown: handleClipPointerDown,
                onClearSelect: () => setSelected(null),
                onAdd: () => {
                  setReplaceTarget(null);
                  setPreferredAudioTrack('music');
                  setSheetLibTab('audio');
                  setSheet('library');
                },
              })}
            </div>
          </div>
        </div>
      </div>

      {/* Bottom Floating Dock */}
      <div className="ed-dock-wrap">
        <div className="ed-dock">
          <button
            type="button"
            className={`ed-dock-btn${sheet === null ? ' active' : ''}`}
            onClick={() => setSheet(null)}
          >
            <Icon name="scissors" size={18} />
            <span>ตัด</span>
          </button>
          <button
            type="button"
            className={`ed-dock-btn${sheet === 'library' && sheetLibTab === 'audio' ? ' active' : ''}`}
            onClick={() => {
              setReplaceTarget(null);
              setPreferredAudioTrack('music');
              setSheetLibTab('audio');
              setSheet('library');
            }}
          >
            <Icon name="music" size={18} />
            <span>เพลง</span>
          </button>
          <button
            type="button"
            className={`ed-dock-btn${sheet === 'voice' ? ' active' : ''}`}
            onClick={() => setSheet('voice')}
          >
            <Icon name="mic" size={18} />
            <span>พากย์</span>
          </button>
          <button
            type="button"
            className="ed-dock-btn"
            onClick={() => navigate('/create')}
          >
            <Icon name="sparkles" size={18} />
            <span>AI</span>
          </button>
        </div>
      </div>

      {/* Bottom Sheets */}
      {sheet && (
        <div
          className="ed-sheet-backdrop"
          onClick={(e) => {
            if (e.target === e.currentTarget && !recording && !exporting) setSheet(null);
          }}
        >
          <div className="ed-sheet">
            <div className="ed-sheet__grab" />
            <div className="ed-sheet__head">
              <span>
                {sheet === 'library'
                  ? replaceTarget
                    ? 'เลือกไฟล์แทนที่'
                    : 'เลือกจากคลัง'
                  : sheet === 'voice'
                    ? 'พากย์เสียง'
                    : 'Export วิดีโอ'}
              </span>
              <button
                type="button"
                className="ed-icon-btn"
                aria-label="ปิด"
                onClick={() => {
                  if (!recording && !exporting) setSheet(null);
                }}
              >
                <Icon name="x" size={18} />
              </button>
            </div>

            {sheet === 'library' && (
              <div className="ed-sheet__body">
                <div className="ed-seg">
                  <button
                    type="button"
                    className={sheetLibTab === 'video' ? 'active' : ''}
                    onClick={() => setSheetLibTab('video')}
                  >
                    วิดีโอ ({libraryVideos.length})
                  </button>
                  <button
                    type="button"
                    className={sheetLibTab === 'audio' ? 'active' : ''}
                    onClick={() => setSheetLibTab('audio')}
                  >
                    เสียง / เพลง ({libraryAudios.length})
                  </button>
                </div>
                <div className="ed-drag-hint">
                  ลากลงแทร็กใน Timeline หรือแตะเพื่อเพิ่มต่อท้าย
                </div>
                <div style={{ marginBottom: 10 }}>
                  {sheetLibTab === 'video' ? (
                    <button
                      type="button"
                      className="ed-pill"
                      style={{ width: '100%' }}
                      onClick={() => localVideoInputRef.current?.click()}
                    >
                      <Icon name="upload" size={14} />
                      <span>นำเข้าวิดีโอจากเครื่อง (.mp4)</span>
                    </button>
                  ) : (
                    <button
                      type="button"
                      className="ed-pill"
                      style={{ width: '100%' }}
                      onClick={() => localAudioInputRef.current?.click()}
                    >
                      <Icon name="upload" size={14} />
                      <span>นำเข้าเสียง / เพลงจากเครื่อง</span>
                    </button>
                  )}
                </div>

                {sheetLibTab === 'video' ? (
                  libraryVideos.length === 0 ? (
                    <div className="muted small" style={{ textAlign: 'center', padding: 16 }}>
                      ยังไม่มีวิดีโอในคลัง — กดนำเข้าจากเครื่องด้านบนได้
                    </div>
                  ) : (
                    <div className="ed-lib-grid">
                      {libraryVideos.map((v) => (
                        <button
                          key={v.id}
                          type="button"
                          className="ed-drag-tile"
                          onPointerDown={(e) => handleSheetAssetPointerDown(e, v)}
                        >
                          <div
                            className="ed-drag-tile__thumb"
                            style={{
                              background: v.thumbnailUrl
                                ? `linear-gradient(rgba(0,0,0,.15), rgba(0,0,0,.65)), url(${v.thumbnailUrl}) center/cover`
                                : v.color,
                            }}
                          >
                            <span>{v.isLocalFile ? 'เครื่อง' : 'AI'}</span>
                            <span className="tabular-nums">{formatTimeMMSS(v.duration)}</span>
                          </div>
                          <div className="ed-drag-tile__name">{v.label}</div>
                        </button>
                      ))}
                    </div>
                  )
                ) : libraryAudios.length === 0 ? (
                  <div className="muted small" style={{ textAlign: 'center', padding: 16 }}>
                    ยังไม่มีไฟล์เสียง — กดนำเข้าเสียง/เพลงจากเครื่องด้านบน
                  </div>
                ) : (
                  <div className="ed-audio-list">
                    {libraryAudios.map((a) => (
                      <button
                        key={a.id}
                        type="button"
                        className="ed-audio-row"
                        onPointerDown={(e) => handleSheetAssetPointerDown(e, a)}
                      >
                        <Icon name={a.kind === 'music' ? 'music' : 'mic'} size={16} />
                        <span className="ed-audio-row__name">{a.label}</span>
                        <span className="muted small tabular-nums">
                          {formatTimeMMSS(a.duration)}
                        </span>
                      </button>
                    ))}
                  </div>
                )}
              </div>
            )}

            {sheet === 'voice' && (
              <div className="ed-rec-panel">
                <button
                  type="button"
                  className={`ed-chip${countdownOn ? ' active' : ''}`}
                  onClick={() => setCountdownOn((v) => !v)}
                >
                  นับถอยหลัง 3-2-1
                </button>
                <div className="ed-rec-wave">
                  {recLevels.map((lvl, i) => (
                    <i key={i} style={{ height: `${Math.round(lvl * 42)}px` }} />
                  ))}
                </div>
                <div className="ed-rec-timer tabular-nums">
                  {countdownVal !== null ? `${countdownVal}...` : `${recSec.toFixed(1)}s`}
                </div>
                <button
                  type="button"
                  className={`ed-rec-btn${recording ? ' recording' : ''}`}
                  aria-label="กดค้างเพื่ออัดเสียง"
                  onPointerDown={(e) => {
                    e.preventDefault();
                    void beginHoldRecord();
                  }}
                  onPointerUp={() => void endHoldRecord()}
                  onPointerCancel={() => void endHoldRecord()}
                  onPointerLeave={() => {
                    if (recording) void endHoldRecord();
                  }}
                >
                  <Icon name="mic" size={30} />
                </button>
                <div className="muted small">
                  {recording
                    ? 'กำลังอัด... ปล่อยเมื่อพูดจบ'
                    : `กดค้างเพื่ออัดเสียงที่ ${formatTimeMMSS(playhead)}`}
                </div>
                <button
                  type="button"
                  className="ed-pill"
                  style={{ width: '100%' }}
                  onClick={() => {
                    setPreferredAudioTrack('voice');
                    localAudioInputRef.current?.click();
                  }}
                >
                  นำเข้าไฟล์เสียงจากเครื่อง
                </button>
              </div>
            )}

            {sheet === 'export' && (
              <div className="ed-sheet__body" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
                <div className="ed-seg">
                  <button
                    type="button"
                    className={resolution === '480p' ? 'active' : ''}
                    onClick={() => setResolution('480p')}
                  >
                    480p
                  </button>
                  <button
                    type="button"
                    className={resolution === '720p' ? 'active' : ''}
                    onClick={() => setResolution('720p')}
                  >
                    720p
                  </button>
                </div>
                <div className="muted small tabular-nums">
                  {timeline.video.length} clip · ความยาวรวม ~{Math.round(videoEnd)}s · 9:16 MP4
                </div>
                {exportError && (
                  <div className="small" style={{ color: 'var(--color-danger)' }} role="alert">
                    {exportError}
                  </div>
                )}
                <button
                  type="button"
                  className="ed-pill ed-pill--primary"
                  style={{ width: '100%', height: 46 }}
                  disabled={exporting || timeline.video.length === 0}
                  onClick={() => void handleExport()}
                >
                  {exporting ? 'กำลัง Render วิดีโอ...' : `Export · ${resolution}`}
                </button>
              </div>
            )}
          </div>
        </div>
      )}

      {toast && (
        <div className={`ed-toast${toast.err ? ' err' : ''}`} role="status">
          {toast.msg}
        </div>
      )}
    </div>
  );
}

function renderSimpleTrack(props: {
  track: 'voice' | 'music';
  label: string;
  accent: string;
  clips: EditorClip[];
  scrollHalfWidth: number;
  selected: { track: TrackKind; id: string } | null;
  onClipDown: (e: React.PointerEvent<HTMLDivElement>, track: TrackKind, clip: EditorClip) => void;
  onClearSelect: () => void;
  onAdd: () => void;
}) {
  const { track, label, accent, clips, scrollHalfWidth, selected, onClipDown, onClearSelect, onAdd } = props;
  const end = clips.reduce((m, c) => Math.max(m, c.start + clipDuration(c)), 0);
  return (
    <div
      className="ed-row ed-row--audio"
      data-track={track}
      onPointerDown={onClearSelect}
    >
      <div className="ed-lead" style={{ left: scrollHalfWidth - 66 }}>
        <div className="ed-lead-chip on" style={{ borderColor: accent, color: accent }}>
          <span>{label}</span>
        </div>
      </div>
      {clips.map((c) => {
        const dur = clipDuration(c);
        const isSel = selected?.track === track && selected.id === c.id;
        return (
          <div
            key={c.id}
            className={`ed-clip${isSel ? ' selected' : ''}`}
            style={{
              left: scrollHalfWidth + c.start * PPS,
              width: Math.max(28, dur * PPS),
              background: c.color,
            }}
            onPointerDown={(e) => onClipDown(e, track, c)}
          >
            <span className="ed-trim left" data-trim="left" />
            <div className="ed-clip__inner" style={{ justifyContent: 'center' }}>
              <span className="ed-clip__name">{c.label}</span>
            </div>
            <span className="ed-trim right" data-trim="right" />
          </div>
        );
      })}
      <button
        type="button"
        className="ed-add-btn small"
        style={{ left: scrollHalfWidth + end * PPS + 8 }}
        aria-label={`เพิ่ม${label}`}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={onAdd}
      >
        +
      </button>
    </div>
  );
}
