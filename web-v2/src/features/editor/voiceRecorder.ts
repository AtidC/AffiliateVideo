import { prepareVoiceAudioWav } from '../../core/audio/wavEncoder';

export interface RecordedVoiceClip {
  blob: Blob;
  url: string;
  durationSec: number;
}

export interface VoiceRecorderHandle {
  stop: () => Promise<RecordedVoiceClip>;
  cancel: () => void;
}

/**
 * Starts real microphone recording via MediaRecorder + optional live amplitude
 * callback (0..1) for animating waveform bars.
 */
export async function startVoiceRecording(
  onLevel?: (level: number) => void,
): Promise<VoiceRecorderHandle> {
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
    throw new Error('เบราว์เซอร์นี้ไม่รองรับการอัดเสียงจากไมโครโฟน');
  }
  const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
  const mimeCandidates = ['audio/webm;codecs=opus', 'audio/webm', 'audio/mp4'];
  const mimeType =
    typeof MediaRecorder !== 'undefined'
      ? mimeCandidates.find((m) => MediaRecorder.isTypeSupported(m)) ?? ''
      : '';
  const recorder = new MediaRecorder(stream, mimeType ? { mimeType } : undefined);
  const chunks: BlobPart[] = [];
  const startedAt = performance.now();
  let stopped = false;
  let rafId = 0;

  let audioCtx: AudioContext | null = null;
  if (onLevel) {
    const Ctx =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext?: typeof AudioContext })
        .webkitAudioContext;
    if (Ctx) {
      audioCtx = new Ctx();
      const source = audioCtx.createMediaStreamSource(stream);
      const analyser = audioCtx.createAnalyser();
      analyser.fftSize = 64;
      source.connect(analyser);
      const data = new Uint8Array(analyser.frequencyBinCount);
      const tick = () => {
        if (stopped) return;
        analyser.getByteFrequencyData(data);
        let sum = 0;
        for (let i = 0; i < data.length; i++) sum += data[i];
        onLevel(Math.min(1, sum / (data.length * 140)));
        rafId = requestAnimationFrame(tick);
      };
      rafId = requestAnimationFrame(tick);
    }
  }

  recorder.ondataavailable = (ev) => {
    if (ev.data && ev.data.size > 0) chunks.push(ev.data);
  };

  const cleanup = () => {
    stopped = true;
    cancelAnimationFrame(rafId);
    stream.getTracks().forEach((t) => t.stop());
    if (audioCtx) {
      void audioCtx.close().catch(() => {});
      audioCtx = null;
    }
  };

  recorder.start(120);

  return {
    cancel() {
      cleanup();
      if (recorder.state !== 'inactive') {
        try {
          recorder.stop();
        } catch {
          // ignore
        }
      }
    },
    stop() {
      return new Promise<RecordedVoiceClip>((resolve, reject) => {
        if (recorder.state === 'inactive') {
          cleanup();
          reject(new Error('การอัดเสียงหยุดไปแล้ว'));
          return;
        }
        recorder.onerror = () => {
          cleanup();
          reject(new Error('อัดเสียงไม่สำเร็จ กรุณาลองอีกครั้ง'));
        };
        recorder.onstop = async () => {
          const elapsed = Math.max(0.5, (performance.now() - startedAt) / 1000);
          cleanup();
          const rawBlob = new Blob(chunks, {
            type: recorder.mimeType || 'audio/webm',
          });
          let finalBlob: Blob = rawBlob;
          let durationSec = Math.round(elapsed * 10) / 10;
          try {
            const file = new File([rawBlob], 'voiceover.webm', {
              type: rawBlob.type,
            });
            const prepared = await prepareVoiceAudioWav(file);
            finalBlob = prepared.blob;
            if (prepared.durationSec > 0) {
              durationSec = Math.round(prepared.durationSec * 10) / 10;
            }
          } catch {
            // Keep raw recorded blob if browser decode/WAV transcode fails.
          }
          resolve({
            blob: finalBlob,
            url: URL.createObjectURL(finalBlob),
            durationSec,
          });
        };
        recorder.stop();
      });
    },
  };
}
