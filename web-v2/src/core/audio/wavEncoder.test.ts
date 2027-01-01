import { describe, expect, it } from 'vitest';
import {
  MAX_VOICE_AUDIO_BYTES,
  encodeMonoWav,
  prepareVoiceAudioWav,
} from './wavEncoder';

describe('encodeMonoWav', () => {
  it('writes a valid 16-bit mono PCM RIFF WAV header and clamped samples', async () => {
    const samples = new Float32Array([-2, -0.5, 0, 0.5, 2]);
    const blob = encodeMonoWav(samples, 24000);
    expect(blob.type).toBe('audio/wav');
    expect(blob.size).toBe(44 + samples.length * 2);

    const bytes = new Uint8Array(await blob.arrayBuffer());
    const view = new DataView(bytes.buffer);
    const ascii = (start: number, len: number) =>
      String.fromCharCode(...bytes.slice(start, start + len));

    expect(ascii(0, 4)).toBe('RIFF');
    expect(view.getUint32(4, true)).toBe(36 + samples.length * 2);
    expect(ascii(8, 4)).toBe('WAVE');
    expect(ascii(12, 4)).toBe('fmt ');
    expect(view.getUint16(20, true)).toBe(1); // PCM
    expect(view.getUint16(22, true)).toBe(1); // mono
    expect(view.getUint32(24, true)).toBe(24000);
    expect(view.getUint16(34, true)).toBe(16);
    expect(ascii(36, 4)).toBe('data');
    expect(view.getUint32(40, true)).toBe(samples.length * 2);

    // Clamped min and max 16-bit signed PCM values.
    expect(view.getInt16(44, true)).toBe(-32768);
    expect(view.getInt16(48, true)).toBe(0);
    expect(view.getInt16(52, true)).toBe(32767);
  });
});

describe('prepareVoiceAudioWav', () => {
  it('rejects empty files and oversized files', async () => {
    const emptyFile = new File([], 'empty.wav', { type: 'audio/wav' });
    await expect(prepareVoiceAudioWav(emptyFile)).rejects.toThrow('ว่างเปล่า');

    const bigFile = new File([new Uint8Array(MAX_VOICE_AUDIO_BYTES + 1)], 'big.mp3', {
      type: 'audio/mpeg',
    });
    await expect(prepareVoiceAudioWav(bigFile)).rejects.toThrow('20 MB');
  });

  it('passes through valid small wav files when AudioContext is unavailable', async () => {
    const wavBlob = encodeMonoWav(new Float32Array(2400), 24000);
    const wavFile = new File([wavBlob], 'voice.wav', { type: 'audio/wav' });
    const prepared = await prepareVoiceAudioWav(wavFile);
    expect(prepared.blob).toBe(wavFile);
    expect(prepared.trimmed).toBe(false);
  });
});
