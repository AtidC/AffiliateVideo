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

export interface PromptShot {
  index: number;
  startSec: number;
  endSec: number;
  tag?: string;
  action: string;
  camera: string;
  dialogue?: string;
  audio?: string;
}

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
  voiceMode: 'character' | 'offscreen' | '';
  videoReferences: VideoReferenceItem[];
  referenceMappings: ReferenceMapping[];
  objectInventory: string[];
  shots: PromptShot[];
  targetDurationSeconds: number;
  referenceCount: number;
  stage: 'storyboard' | 'compiled' | '';
}

export function totalSeconds(plan: VideoPromptPlan): number {
  return plan.scenes.reduce((sum, s) => sum + s.durationSeconds, 0);
}

function stringArray(value: unknown): string[] {
  return Array.isArray(value)
    ? value.filter((v): v is string => typeof v === 'string')
    : [];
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
      action: String(s.action ?? ''),
      camera: String(s.camera ?? ''),
      ...(s.dialogue !== undefined ? { dialogue: String(s.dialogue) } : {}),
      ...(s.audio !== undefined ? { audio: String(s.audio) } : {}),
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
      json.voiceMode === 'character' || json.voiceMode === 'offscreen'
        ? json.voiceMode
        : '',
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
  videoReferences: [],
  referenceMappings: [],
  objectInventory: [],
  shots: [],
  targetDurationSeconds: 0,
  referenceCount: 0,
  stage: '',
};
