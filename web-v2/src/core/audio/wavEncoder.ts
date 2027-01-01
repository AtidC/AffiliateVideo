export const MAX_VOICE_AUDIO_BYTES = 20 * 1024 * 1024;
export const MAX_FALLBACK_WAV_BYTES = 10 * 1024 * 1024;
export const MIN_VOICE_SECONDS = 1;
export const MAX_VOICE_SECONDS = 20;
export const TARGET_SAMPLE_RATE = 24000;

export interface PreparedVoiceAudio {
  blob: Blob;
  durationSec: number;
  trimmed: boolean;
}

/**
 * Pure 16-bit mono PCM RIFF WAV encoder (`audio/wav`).
 * Works in both browser and Node unit tests with zero external dependencies.
 */
export function encodeMonoWav(samples: Float32Array, sampleRate: number): Blob {
  const numChannels = 1;
  const bitsPerSample = 16;
  const byteRate = (sampleRate * numChannels * bitsPerSample) / 8;
  const blockAlign = (numChannels * bitsPerSample) / 8;
  const dataSize = samples.length * 2;
  const buffer = new ArrayBuffer(44 + dataSize);
  const view = new DataView(buffer);

  const writeAscii = (offset: number, text: string) => {
    for (let i = 0; i < text.length; i++) {
      view.setUint8(offset + i, text.charCodeAt(i));
    }
  };

  writeAscii(0, 'RIFF');
  view.setUint32(4, 36 + dataSize, true);
  writeAscii(8, 'WAVE');
  writeAscii(12, 'fmt ');
  view.setUint32(16, 16, true); // PCM chunk size
  view.setUint16(20, 1, true); // PCM format
  view.setUint16(22, numChannels, true);
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, byteRate, true);
  view.setUint16(32, blockAlign, true);
  view.setUint16(34, bitsPerSample, true);
  writeAscii(36, 'data');
  view.setUint32(40, dataSize, true);

  let offset = 44;
  for (let i = 0; i < samples.length; i++) {
    const s = Math.max(-1, Math.min(1, samples[i]));
    view.setInt16(offset, s < 0 ? Math.round(s * 0x8000) : Math.round(s * 0x7fff), true);
    offset += 2;
  }
  return new Blob([buffer], { type: 'audio/wav' });
}

function mixToMono(audioBuffer: AudioBuffer): Float32Array {
  const length = audioBuffer.length;
  const channels = audioBuffer.numberOfChannels;
  if (channels <= 1) {
    return audioBuffer.getChannelData(0).slice();
  }
  const mono = new Float32Array(length);
  for (let ch = 0; ch < channels; ch++) {
    const data = audioBuffer.getChannelData(ch);
    for (let i = 0; i < length; i++) {
      mono[i] += data[i] / channels;
    }
  }
  return mono;
}

function resampleLinear(
  samples: Float32Array,
  fromRate: number,
  toRate: number,
): Float32Array {
  if (fromRate === toRate || samples.length === 0) return samples;
  const targetLen = Math.max(1, Math.round((samples.length * toRate) / fromRate));
  const out = new Float32Array(targetLen);
  const ratio = fromRate / toRate;
  for (let i = 0; i < targetLen; i++) {
    const srcPos = i * ratio;
    const idx = Math.floor(srcPos);
    const frac = srcPos - idx;
    const s0 = samples[idx] ?? 0;
    const s1 = samples[Math.min(idx + 1, samples.length - 1)] ?? s0;
    out[i] = s0 + (s1 - s0) * frac;
  }
  return out;
}

function isWavFile(file: File): boolean {
  const type = (file.type || '').toLowerCase();
  if (type === 'audio/wav' || type === 'audio/x-wav') return true;
  return /\.wav$/i.test(file.name);
}

/**
 * Validates and converts an uploaded voice reference clip (mp3/m4a/wav/ogg/webm)
 * into a compact 24kHz mono 16-bit PCM WAV blob ready for Higgsfield's presigned
 * audio upload endpoint.
 */
export async function prepareVoiceAudioWav(file: File): Promise<PreparedVoiceAudio> {
  if (file.size === 0) {
    throw new Error('ไฟล์เสียงว่างเปล่า กรุณาเลือกไฟล์ใหม่');
  }
  if (file.size > MAX_VOICE_AUDIO_BYTES) {
    throw new Error('ไฟล์เสียงใหญ่เกินไป (สูงสุด 20 MB)');
  }

  const AudioCtx =
    typeof window !== 'undefined'
      ? window.AudioContext ||
        (window as unknown as { webkitAudioContext?: typeof AudioContext })
          .webkitAudioContext
      : undefined;

  if (!AudioCtx) {
    if (isWavFile(file) && file.size <= MAX_FALLBACK_WAV_BYTES) {
      return { blob: file, durationSec: 0, trimmed: false };
    }
    throw new Error('เบราว์เซอร์ไม่รองรับการแปลงไฟล์เสียงนี้ กรุณาอัปโหลดไฟล์ .wav (ไม่เกิน 10 MB)');
  }

  let ctx: AudioContext | null = null;
  try {
    const arrayBuffer = await file.arrayBuffer();
    ctx = new AudioCtx();
    const decoded = await ctx.decodeAudioData(arrayBuffer.slice(0));
    if (decoded.duration < MIN_VOICE_SECONDS) {
      throw new Error('ไฟล์เสียงสั้นเกินไป กรุณาใช้คลิปเสียงพูดอย่างน้อย 1 วินาที');
    }
    const rawMono = mixToMono(decoded);
    const maxSamples = Math.floor(decoded.sampleRate * MAX_VOICE_SECONDS);
    const trimmed = rawMono.length > maxSamples;
    const clipped = trimmed ? rawMono.subarray(0, maxSamples) : rawMono;
    const resampled = resampleLinear(clipped, decoded.sampleRate, TARGET_SAMPLE_RATE);
    const blob = encodeMonoWav(resampled, TARGET_SAMPLE_RATE);
    return {
      blob,
      durationSec: Math.min(decoded.duration, MAX_VOICE_SECONDS),
      trimmed,
    };
  } catch (err) {
    if (err instanceof Error && err.message.startsWith('ไฟล์เสียง')) {
      throw err;
    }
    if (isWavFile(file) && file.size <= MAX_FALLBACK_WAV_BYTES) {
      return { blob: file, durationSec: 0, trimmed: false };
    }
    throw new Error('ไม่สามารถอ่านไฟล์เสียงได้ กรุณาลองไฟล์ .wav หรือ .mp3 อื่น');
  } finally {
    if (ctx) {
      try {
        await ctx.close();
      } catch {
        // Ignore close errors.
      }
    }
  }
}
