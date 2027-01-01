import { api } from '../../core/api/client';
import type { TimelineState } from './timelineModel';

export interface ExportEditorVideoInput {
  resolution: '480p' | '720p';
  originalSound: boolean;
  timeline: TimelineState;
  localFiles: Map<string, Blob>;
}

/**
 * Sends the timeline spec + any local device media blobs to POST /v1/editor/export
 * and returns the rendered 9:16 MP4 blob.
 */
export async function exportEditedVideo(
  input: ExportEditorVideoInput,
  signal?: AbortSignal,
): Promise<Blob> {
  const form = new FormData();
  let fileSeq = 0;

  const mapMedia = (sourceUrl: string, isLocal?: boolean): { sourceUrl?: string; uploadKey?: string } => {
    const localBlob = isLocal ? input.localFiles.get(sourceUrl) : undefined;
    if (localBlob) {
      const key = `file_${fileSeq++}`;
      const ext = localBlob.type.includes('wav')
        ? '.wav'
        : localBlob.type.includes('mpeg')
          ? '.mp3'
          : localBlob.type.includes('webm')
            ? '.webm'
            : '.mp4';
      form.append(key, localBlob, `${key}${ext}`);
      return { uploadKey: key };
    }
    return { sourceUrl };
  };

  const videoClips = input.timeline.video.map((c) => ({
    ...mapMedia(c.sourceUrl, c.isLocalFile),
    srcIn: c.srcIn,
    srcOut: c.srcOut,
    speed: c.speed,
    volume: c.volume,
  }));

  const audioClips = [...input.timeline.voice, ...input.timeline.music].map((c) => ({
    ...mapMedia(c.sourceUrl, c.isLocalFile),
    start: c.start,
    srcIn: c.srcIn,
    srcOut: c.srcOut,
    volume: c.volume,
    kind: c.type === 'music' ? 'music' : 'voice',
  }));

  form.append(
    'spec',
    JSON.stringify({
      resolution: input.resolution,
      originalSound: input.originalSound,
      videoClips,
      audioClips,
    }),
  );

  return api.postFormBlob('/v1/editor/export', form, signal);
}

export function triggerBlobDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
}
