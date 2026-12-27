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
  referenceMappings: ReferenceMapping[];
  objectInventory: string[];
  shots: PromptShot[];
  targetDurationSeconds: number;
  referenceCount: number;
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
    referenceMappings,
    objectInventory: stringArray(json.objectInventory),
    shots,
    targetDurationSeconds:
      Number.isFinite(targetDurationSeconds) && targetDurationSeconds >= 2 && targetDurationSeconds <= 45
        ? targetDurationSeconds
        : 0,
    referenceCount: Number(json.referenceCount ?? 0),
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
  referenceMappings: [],
  objectInventory: [],
  shots: [],
  targetDurationSeconds: 0,
  referenceCount: 0,
};
