export interface StoryboardScene {
  id: string;
  purpose: string;
  durationSeconds: number;
  visualAction: string;
  camera: string;
  voiceover: string;
  onScreenText: string;
  r2vPrompt: string;
}

export type VideoReferencePurpose =
  | 'demo_action'
  | 'camera_motion'
  | 'pacing_transition'
  | 'lighting_style'
  | 'other';

export const VIDEO_PURPOSE_LABELS: Record<VideoReferencePurpose, string> = {
  demo_action: 'ท่าทาง / การสาธิตสินค้า',
  camera_motion: 'มุมกล้อง / การเคลื่อนไหวกล้อง',
  pacing_transition: 'จังหวะการตัดต่อ / Transition',
  lighting_style: 'โทนสี / แสง / สไตล์ภาพ',
  other: 'อื่น ๆ (ระบุเอง)',
};

export interface VideoReferenceItem {
  url: string;
  startSec: number;
  endSec: number;
  purpose: VideoReferencePurpose;
  note?: string;
  timingHint?: string;
}

export function formatSecondsMMSS(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '00:00';
  const total = Math.round(sec);
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

export function parseMMSS(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return 0;
  if (/^\d+(?:\.\d+)?$/.test(trimmed)) {
    const val = Number(trimmed);
    return Number.isFinite(val) && val >= 0 ? val : null;
  }
  const m = trimmed.match(/^(\d+):([0-5]?\d)(?:\.(\d+))?$/);
  if (!m) return null;
  const mins = Number(m[1]);
  const secs = Number(m[2]) + (m[3] ? Number(`0.${m[3]}`) : 0);
  return mins * 60 + secs;
}

export interface ReferenceMapping {
  code: string;
  role?: string;
  retain: string;
  ignore?: string;
}

export type VoiceMode =
  | 'character'
  | 'narrator'
  | 'offscreen_person'
  | 'none'
  | 'offscreen';

export type VisualSource = 'ai' | 'saved' | 'upload' | 'offscreen';
export type CharacterReferenceTrait = 'face' | 'hair' | 'body';
export type ProductImageEditMode = 'none' | 'crop_head' | 'blur_face';
/** @deprecated v2.3 type retained only for backward compatibility with older D1 payloads. */
export type SpeakingRole = 'synced' | 'inner_monologue' | 'offscreen' | 'silent';
export type VoiceSource = 'ai' | 'voice_reference' | 'vocal_track';
export type BGMMode = 'ai' | 'none' | 'bgm_reference';

export interface CastMemberSpec {
  id?: string;
  name: string;
  visualSource: VisualSource;
  characterId?: string;
  imageUrl?: string;
  visualTraits?: string;
  referenceTraits?: CharacterReferenceTrait[];
  /** @deprecated Optional for backward compatibility; ignored for prompt locking. */
  speakingRole?: SpeakingRole;
  voiceSource: VoiceSource;
  voiceTraits?: string;
  audioUrl?: string;
}

export interface NarratorAudioSpec {
  enabled: boolean;
  source: VoiceSource;
  voiceTraits?: string;
  audioUrl?: string;
}

export interface BGMAudioSpec {
  mode: BGMMode;
  prompt?: string;
  audioUrl?: string;
}

export interface ClipAudioSpec {
  noSpeech?: boolean;
  narrator: NarratorAudioSpec;
  bgm: BGMAudioSpec;
}

export interface CharacterVoiceSpec {
  name: string;
  role?: string;
  onScreen: boolean;
  appearance?: string;
  voice?: string;
  imageRef?: string;
  audioRef?: string;
}

export interface ShotBeat {
  type: 'direction' | 'line' | 'action' | 'sfx' | string;
  speaker?: string;
  delivery?: string;
  mode?: 'synced' | 'offscreen' | 'vo' | 'inner_monologue' | string;
  text: string;
}

export interface PromptShot {
  index: number;
  startSec: number;
  endSec: number;
  tag?: string;
  /** Canonical v2.5 chronological screenplay beats (`direction` + `line`). */
  beats?: ShotBeat[];
  /** @deprecated Legacy flat field kept for backward compatibility with older D1 plans. */
  action?: string;
  /** @deprecated Legacy flat field kept for backward compatibility with older D1 plans. */
  camera?: string;
  /** @deprecated Legacy flat field kept for backward compatibility with older D1 plans. */
  dialogue?: string;
  /** @deprecated Legacy flat field kept for backward compatibility with older D1 plans. */
  audio?: string;
}

function wrapSFX(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return '';
  if (trimmed.startsWith('{') && trimmed.endsWith('}')) return trimmed;
  return `{${trimmed}}`;
}

function isSilentDialogueText(raw: string): boolean {
  const trimmed = raw.trim();
  if (!trimmed) return true;
  return trimmed.startsWith('(เงียบ') || trimmed.toLowerCase() === 'none';
}

/**
 * Normalizes a shot's body into chronological 2-type screenplay beats
 * (`direction` + `line`). Legacy `action` / `sfx` beat types normalize to
 * `direction` (`sfx` wrapped in `{...}`), and legacy flat shots without
 * `beats` synthesize 1 `direction` beat + optional 1 `line` beat.
 */
export function normalizeShotBeats(shot: {
  beats?: ShotBeat[];
  action?: string;
  camera?: string;
  dialogue?: string;
  audio?: string;
}): ShotBeat[] {
  if (shot.beats && shot.beats.length > 0) {
    return shot.beats.map((beat) => {
      const rawType = (beat.type ?? '').trim().toLowerCase();
      if (rawType === 'line') {
        return {
          ...beat,
          type: 'line',
          text: beat.text ?? '',
        };
      }
      if (rawType === 'sfx') {
        return {
          ...beat,
          type: 'direction',
          text: wrapSFX(beat.text ?? ''),
        };
      }
      return {
        ...beat,
        type: 'direction',
        text: beat.text ?? '',
      };
    });
  }

  const beats: ShotBeat[] = [];
  const dirParts = [
    shot.camera?.trim() ?? '',
    shot.action?.trim() ?? '',
    shot.audio?.trim() ?? '',
  ].filter((part) => part.length > 0);
  if (dirParts.length > 0) {
    beats.push({ type: 'direction', text: dirParts.join(' · ') });
  }
  const dialogue = shot.dialogue?.trim() ?? '';
  if (dialogue.length > 0 && !isSilentDialogueText(dialogue)) {
    beats.push({ type: 'line', mode: 'synced', text: dialogue });
  }
  return beats;
}

export type StoryboardGridStatus = '' | 'generating' | 'ready' | 'failed';

export interface VideoPromptPlan {
  projectId: string;
  revision: number;
  status: string;
  productTitle: string;
  concept: string;
  audience: string;
  character: string;
  visualDirection: string;
  hook: string;
  script: string;
  audio: string;
  cta: string;
  rationale: string;
  videoPrompt: string;
  scenes: StoryboardScene[];
  estimatedCostSatang: number;
  facts: string[];
  unknowns: string[];
  overview: string;
  voiceDirection: string;
  voiceAudioUrl: string;
  secondaryVoiceAudioUrl: string;
  voiceMode: VoiceMode | '';
  cast: CastMemberSpec[];
  clipAudio: ClipAudioSpec | null;
  productImageEdits: ProductImageEditMode[];
  presetId: string;
  archetype: string;
  characters: CharacterVoiceSpec[];
  performanceDirection: string;
  soundPolicy: string;
  cameraGrammar: string;
  ending: string;
  videoReferences: VideoReferenceItem[];
  referenceMappings: ReferenceMapping[];
  objectInventory: string[];
  shots: PromptShot[];
  targetDurationSeconds: number;
  referenceCount: number;
  stage: 'storyboard' | 'compiled' | '';
  sceneImageUrl: string;
  sceneDescription: string;
  storyboardGridUrl: string;
  storyboardGridStatus: StoryboardGridStatus;
  storyboardGridModel: string;
  storyboardGridError: string;
}

export function totalSeconds(plan: VideoPromptPlan): number {
  return plan.scenes.reduce((sum, s) => sum + s.durationSeconds, 0);
}

function stringArray(value: unknown): string[] {
  return Array.isArray(value)
    ? value.filter((v): v is string => typeof v === 'string')
    : [];
}

function parseVisualSource(raw: unknown): VisualSource {
  if (raw === 'saved' || raw === 'upload' || raw === 'offscreen') return raw;
  return 'ai';
}

function parseSpeakingRole(raw: unknown): SpeakingRole | undefined {
  if (raw === 'synced' || raw === 'inner_monologue' || raw === 'offscreen' || raw === 'silent') {
    return raw;
  }
  return undefined;
}

function parseVoiceSource(raw: unknown): VoiceSource {
  if (raw === 'voice_reference' || raw === 'vocal_track') return raw;
  return 'ai';
}

function parseBGMMode(raw: unknown): BGMMode {
  if (raw === 'none' || raw === 'bgm_reference') return raw;
  return 'ai';
}

function parseReferenceTraits(raw: unknown): CharacterReferenceTrait[] | undefined {
  if (!Array.isArray(raw)) return undefined;
  const seen = new Set<CharacterReferenceTrait>();
  for (const item of raw) {
    if (typeof item !== 'string') continue;
    const normalized = item.trim().toLowerCase();
    if (normalized === 'face' || normalized === 'hair' || normalized === 'body') {
      seen.add(normalized);
    }
  }
  return seen.size > 0 ? Array.from(seen) : undefined;
}

function parseProductImageEdits(raw: unknown): ProductImageEditMode[] {
  if (!Array.isArray(raw)) return [];
  return raw.map((item): ProductImageEditMode => {
    if (typeof item !== 'string') return 'none';
    const normalized = item.trim().toLowerCase();
    if (normalized === 'crop_head' || normalized === 'blur_face') {
      return normalized;
    }
    return 'none';
  });
}

function parseCast(raw: unknown): CastMemberSpec[] {
  if (!Array.isArray(raw)) return [];
  return raw
    .filter((item): item is Record<string, unknown> => typeof item === 'object' && item !== null)
    .map((item) => {
      const legacyRole = parseSpeakingRole(item.speakingRole);
      const visualTraits =
        item.visualTraits !== undefined ? String(item.visualTraits).trim() : '';
      const referenceTraits = parseReferenceTraits(item.referenceTraits);
      return {
        ...(item.id !== undefined && String(item.id).trim() ? { id: String(item.id) } : {}),
        name: String(item.name ?? ''),
        visualSource: parseVisualSource(item.visualSource),
        ...(item.characterId !== undefined && String(item.characterId).trim()
          ? { characterId: String(item.characterId) }
          : {}),
        ...(item.imageUrl !== undefined && String(item.imageUrl).trim()
          ? { imageUrl: String(item.imageUrl) }
          : {}),
        ...(visualTraits ? { visualTraits } : {}),
        ...(referenceTraits ? { referenceTraits } : {}),
        ...(legacyRole !== undefined ? { speakingRole: legacyRole } : {}),
        voiceSource: parseVoiceSource(item.voiceSource),
        ...(item.voiceTraits !== undefined && String(item.voiceTraits).trim()
          ? { voiceTraits: String(item.voiceTraits) }
          : {}),
        ...(item.audioUrl !== undefined && String(item.audioUrl).trim()
          ? { audioUrl: String(item.audioUrl) }
          : {}),
      };
    });
}

function parseClipAudio(raw: unknown): ClipAudioSpec | null {
  if (typeof raw !== 'object' || raw === null) return null;
  const obj = raw as Record<string, unknown>;
  const narr = (typeof obj.narrator === 'object' && obj.narrator !== null
    ? obj.narrator
    : {}) as Record<string, unknown>;
  const bgm = (typeof obj.bgm === 'object' && obj.bgm !== null
    ? obj.bgm
    : {}) as Record<string, unknown>;
  return {
    ...(obj.noSpeech === true ? { noSpeech: true } : {}),
    narrator: {
      enabled: narr.enabled === true,
      source: parseVoiceSource(narr.source),
      ...(narr.voiceTraits !== undefined && String(narr.voiceTraits).trim()
        ? { voiceTraits: String(narr.voiceTraits) }
        : {}),
      ...(narr.audioUrl !== undefined && String(narr.audioUrl).trim()
        ? { audioUrl: String(narr.audioUrl) }
        : {}),
    },
    bgm: {
      mode: parseBGMMode(bgm.mode),
      ...(bgm.prompt !== undefined && String(bgm.prompt).trim()
        ? { prompt: String(bgm.prompt).trim() }
        : {}),
      ...(bgm.audioUrl !== undefined && String(bgm.audioUrl).trim()
        ? { audioUrl: String(bgm.audioUrl) }
        : {}),
    },
  };
}

/**
 * Derives effective legacy voiceMode from v2.4 cast[] + clipAudio.
 * Speaking mode is NOT forced per character; only visualSource==='offscreen'
 * and clipAudio.noSpeech restrict visibility or speech.
 */
export function deriveVoiceModeFromCast(
  cast: CastMemberSpec[],
  clipAudio: ClipAudioSpec | null,
): Exclude<VoiceMode, 'offscreen'> {
  if (clipAudio?.noSpeech === true) return 'none';
  let hasOnScreen = false;
  let hasOffscreen = false;
  for (const member of cast) {
    if (member.visualSource === 'offscreen') {
      hasOffscreen = true;
    } else {
      hasOnScreen = true;
    }
  }
  if (hasOnScreen) return 'character';
  if (hasOffscreen) return 'offscreen_person';
  if (clipAudio?.narrator.enabled) return 'narrator';
  return 'offscreen_person';
}

/**
 * Builds generation run references in exact deterministic order:
 * product images -> cast character images -> (if !noSpeech: cast audios ->
 * narrator audio) -> bgm audio -> reference videos (falls back to legacy flat
 * fields when cast[] and clipAudio are absent).
 */
export function buildDeterministicReferences(input: {
  productImages: string[];
  characterImageUrl?: string | null;
  sceneImageUrl?: string | null;
  cast?: CastMemberSpec[];
  clipAudio?: ClipAudioSpec | null;
  voiceAudioUrl?: string | null;
  secondaryVoiceAudioUrl?: string | null;
  videoReferences?: VideoReferenceItem[];
}): Array<{ type: string; url: string }> {
  const refs: Array<{ type: string; url: string }> = [];
  for (const url of input.productImages) {
    const trimmed = url.trim();
    if (trimmed) refs.push({ type: 'product_image', url: trimmed });
  }
  const cast = input.cast ?? [];
  const clipAudio = input.clipAudio ?? null;
  const useCastModel = cast.length > 0 || clipAudio !== null;

  if (useCastModel) {
    const noSpeech = clipAudio?.noSpeech === true;
    for (const member of cast) {
      if (member.visualSource !== 'offscreen' && member.imageUrl?.trim()) {
        refs.push({ type: 'character_image', url: member.imageUrl.trim() });
      }
    }
    if (input.sceneImageUrl?.trim()) {
      refs.push({ type: 'scene_image', url: input.sceneImageUrl.trim() });
    }
    if (!noSpeech) {
      for (const member of cast) {
        if (member.voiceSource !== 'ai' && member.audioUrl?.trim()) {
          refs.push({ type: 'voice_audio', url: member.audioUrl.trim() });
        }
      }
      if (
        clipAudio?.narrator.enabled &&
        clipAudio.narrator.source !== 'ai' &&
        clipAudio.narrator.audioUrl?.trim()
      ) {
        refs.push({ type: 'voice_audio', url: clipAudio.narrator.audioUrl.trim() });
      }
    }
    if (
      clipAudio?.bgm.mode === 'bgm_reference' &&
      clipAudio.bgm.audioUrl?.trim()
    ) {
      refs.push({ type: 'bgm_audio', url: clipAudio.bgm.audioUrl.trim() });
    }
  } else {
    if (input.characterImageUrl?.trim()) {
      refs.push({ type: 'character_image', url: input.characterImageUrl.trim() });
    }
    if (input.sceneImageUrl?.trim()) {
      refs.push({ type: 'scene_image', url: input.sceneImageUrl.trim() });
    }
    if (input.voiceAudioUrl?.trim()) {
      refs.push({ type: 'voice_audio', url: input.voiceAudioUrl.trim() });
    }
    if (input.secondaryVoiceAudioUrl?.trim()) {
      refs.push({ type: 'voice_audio', url: input.secondaryVoiceAudioUrl.trim() });
    }
  }

  for (const vr of input.videoReferences ?? []) {
    if (vr.url.trim()) {
      refs.push({ type: 'reference_video', url: vr.url.trim() });
    }
  }
  return refs;
}

export function parseVideoPromptPlan(
  json: Record<string, unknown>,
  estimatedCostSatang = 0,
): VideoPromptPlan {
  const product = (json.product as Record<string, unknown> | undefined) ?? {};
  const scenes = ((json.scenes as unknown[] | undefined) ?? [])
    .filter((s): s is Record<string, unknown> => typeof s === 'object' && s !== null)
    .map((s) => ({
      id: String(s.sceneId ?? ''),
      purpose: String(s.purpose ?? ''),
      durationSeconds: Number(s.durationSeconds ?? 0),
      visualAction: String(s.visualAction ?? ''),
      camera: String(s.camera ?? ''),
      voiceover: String(s.voiceover ?? ''),
      onScreenText: String(s.onScreenText ?? ''),
      r2vPrompt: String(s.r2vPrompt ?? ''),
    }));
  const referenceMappings = ((json.referenceMappings as unknown[] | undefined) ?? [])
    .filter((m): m is Record<string, unknown> => typeof m === 'object' && m !== null)
    .map((m) => ({
      code: String(m.code ?? ''),
      ...(m.role !== undefined ? { role: String(m.role) } : {}),
      retain: String(m.retain ?? ''),
      ...(m.ignore !== undefined ? { ignore: String(m.ignore) } : {}),
    }));
  const shots = ((json.shots as unknown[] | undefined) ?? [])
    .filter((s): s is Record<string, unknown> => typeof s === 'object' && s !== null)
    .map((s) => ({
      index: Number(s.index ?? 0),
      startSec: Number(s.startSec ?? 0),
      endSec: Number(s.endSec ?? 0),
      ...(s.tag !== undefined ? { tag: String(s.tag) } : {}),
      ...(s.action !== undefined ? { action: String(s.action) } : {}),
      ...(s.camera !== undefined ? { camera: String(s.camera) } : {}),
      ...(s.dialogue !== undefined ? { dialogue: String(s.dialogue) } : {}),
      ...(s.audio !== undefined ? { audio: String(s.audio) } : {}),
      ...(Array.isArray(s.beats)
        ? {
            beats: s.beats
              .filter((b): b is Record<string, unknown> => typeof b === 'object' && b !== null)
              .map((b) => ({
                type: String(b.type ?? 'direction'),
                ...(b.speaker !== undefined ? { speaker: String(b.speaker) } : {}),
                ...(b.delivery !== undefined ? { delivery: String(b.delivery) } : {}),
                ...(b.mode !== undefined ? { mode: String(b.mode) } : {}),
                text: String(b.text ?? ''),
              })),
          }
        : {}),
    }));
  const characters: CharacterVoiceSpec[] = ((json.characters as unknown[] | undefined) ?? [])
    .filter((c): c is Record<string, unknown> => typeof c === 'object' && c !== null)
    .map((c) => ({
      name: String(c.name ?? ''),
      ...(c.role !== undefined ? { role: String(c.role) } : {}),
      onScreen: c.onScreen !== false,
      ...(c.appearance !== undefined ? { appearance: String(c.appearance) } : {}),
      ...(c.voice !== undefined ? { voice: String(c.voice) } : {}),
      ...(c.imageRef !== undefined ? { imageRef: String(c.imageRef) } : {}),
      ...(c.audioRef !== undefined ? { audioRef: String(c.audioRef) } : {}),
    }));
  const videoReferences: VideoReferenceItem[] = ((json.videoReferences as unknown[] | undefined) ?? [])
    .filter((v): v is Record<string, unknown> => typeof v === 'object' && v !== null)
    .map((v) => {
      const purposeRaw = String(v.purpose ?? 'demo_action');
      const purpose: VideoReferencePurpose =
        purposeRaw === 'demo_action' ||
        purposeRaw === 'camera_motion' ||
        purposeRaw === 'pacing_transition' ||
        purposeRaw === 'lighting_style' ||
        purposeRaw === 'other'
          ? purposeRaw
          : 'demo_action';
      return {
        url: String(v.url ?? ''),
        startSec: Number(v.startSec ?? 0),
        endSec: Number(v.endSec ?? 0),
        purpose,
        ...(v.note !== undefined ? { note: String(v.note) } : {}),
        ...(v.timingHint !== undefined ? { timingHint: String(v.timingHint) } : {}),
      };
    });
  const targetDurationSeconds = Number(json.targetDurationSeconds ?? 0);
  return {
    projectId: String(json.projectId ?? ''),
    revision: Number(json.revision ?? 1),
    status: String(json.status ?? 'draft'),
    productTitle: String(json.productTitle ?? ''),
    concept: String(json.concept ?? ''),
    audience: String(json.audience ?? ''),
    character: String(json.character ?? ''),
    visualDirection: String(json.visualDirection ?? ''),
    hook: String(json.hook ?? ''),
    script: String(json.script ?? ''),
    audio: String(json.audio ?? ''),
    cta: String(json.cta ?? ''),
    rationale: String(json.rationale ?? ''),
    videoPrompt:
      String(json.videoPrompt ?? '') ||
      scenes.map((scene) => scene.r2vPrompt).filter(Boolean).join('\n\n'),
    scenes,
    estimatedCostSatang,
    facts: stringArray(product.facts),
    unknowns: stringArray(product.unknowns),
    // v2.0 fields (fallback overview ← concept keeps legacy plans rendering).
    overview: String(json.overview ?? '') || String(json.concept ?? ''),
    voiceDirection: String(json.voiceDirection ?? ''),
    voiceAudioUrl: String(json.voiceAudioUrl ?? ''),
    secondaryVoiceAudioUrl: String(json.secondaryVoiceAudioUrl ?? ''),
    voiceMode:
      json.voiceMode === 'character' ||
      json.voiceMode === 'narrator' ||
      json.voiceMode === 'offscreen_person' ||
      json.voiceMode === 'none' ||
      json.voiceMode === 'offscreen'
        ? json.voiceMode
        : '',
    cast: parseCast(json.cast),
    clipAudio: parseClipAudio(json.clipAudio),
    productImageEdits: parseProductImageEdits(json.productImageEdits),
    presetId: String(json.presetId ?? ''),
    archetype: String(json.archetype ?? ''),
    characters,
    performanceDirection: String(json.performanceDirection ?? ''),
    soundPolicy: String(json.soundPolicy ?? ''),
    cameraGrammar: String(json.cameraGrammar ?? ''),
    ending: String(json.ending ?? ''),
    videoReferences,
    referenceMappings,
    objectInventory: stringArray(json.objectInventory),
    shots,
    targetDurationSeconds:
      Number.isFinite(targetDurationSeconds) && targetDurationSeconds >= 2 && targetDurationSeconds <= 45
        ? targetDurationSeconds
        : 0,
    referenceCount: Number(json.referenceCount ?? 0),
    stage:
      json.stage === 'storyboard' || json.stage === 'compiled'
        ? json.stage
        : '',
    sceneImageUrl: String(json.sceneImageUrl ?? ''),
    sceneDescription: String(json.sceneDescription ?? ''),
    storyboardGridUrl: String(json.storyboardGridUrl ?? ''),
    storyboardGridStatus:
      json.storyboardGridStatus === 'generating' ||
      json.storyboardGridStatus === 'ready' ||
      json.storyboardGridStatus === 'failed'
        ? json.storyboardGridStatus
        : '',
    storyboardGridModel: String(json.storyboardGridModel ?? ''),
    storyboardGridError: String(json.storyboardGridError ?? ''),
  };
}

/// Empty initial state used before a project's VideoPromptPlan is loaded or generated.
export const emptyVideoPromptPlan: VideoPromptPlan = {
  projectId: '',
  revision: 1,
  status: 'draft',
  productTitle: '',
  concept: '',
  audience: '',
  character: '',
  visualDirection: '',
  hook: '',
  script: '',
  audio: '',
  cta: '',
  rationale: '',
  videoPrompt: '',
  scenes: [],
  estimatedCostSatang: 0,
  facts: [],
  unknowns: [],
  overview: '',
  voiceDirection: '',
  voiceAudioUrl: '',
  secondaryVoiceAudioUrl: '',
  voiceMode: '',
  cast: [],
  clipAudio: null,
  productImageEdits: [],
  presetId: '',
  archetype: '',
  characters: [],
  performanceDirection: '',
  soundPolicy: '',
  cameraGrammar: '',
  ending: '',
  videoReferences: [],
  referenceMappings: [],
  objectInventory: [],
  shots: [],
  targetDurationSeconds: 0,
  referenceCount: 0,
  stage: '',
  sceneImageUrl: '',
  sceneDescription: '',
  storyboardGridUrl: '',
  storyboardGridStatus: '',
  storyboardGridModel: '',
  storyboardGridError: '',
};
