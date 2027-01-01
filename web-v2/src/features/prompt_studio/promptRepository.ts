import { api } from '../../core/api/client';
import type { ProjectSummary } from '../projects/projectsRepository';
import {
  parseVideoPromptPlan,
  type CastMemberSpec,
  type ClipAudioSpec,
  type ProductImageEditMode,
  type VideoPromptPlan,
  type VideoReferenceItem,
} from './videoPromptPlan';

export interface GeneratePromptInput {
  projectId: string;
  productTitle: string;
  productFacts: string[];
  unknowns: string[];
  brief: string;
  format: string;
  character: string;
  productImages?: string[];
  productImageEdits?: ProductImageEditMode[];
  durationSeconds?: number;
  characterImageUrl?: string;
  voiceAudioUrl?: string;
  secondaryVoiceAudioUrl?: string;
  voiceMode?: 'character' | 'narrator' | 'offscreen_person' | 'none' | 'offscreen';
  cast?: CastMemberSpec[];
  clipAudio?: ClipAudioSpec;
  presetId?: string;
  archetype?: string;
  videoReferences?: VideoReferenceItem[];
  sceneImageUrl?: string;
  sceneDescription?: string;
}

export const VIDEO_FORMAT = '9:16' as const;

export function buildPromptRequest(
  input: Omit<GeneratePromptInput, 'format'>,
): GeneratePromptInput {
  return { ...input, format: VIDEO_FORMAT };
}

export function buildRecoveryPromptInput(
  project: ProjectSummary,
  character?: {
    id?: string;
    name?: string;
    sourceUri?: string;
    voiceAudioUri?: string;
  } | null,
): GeneratePromptInput {
  const charUri = character?.sourceUri?.trim() || '';
  const resolvedVoice = project.voiceAudioUrl?.trim() || character?.voiceAudioUri?.trim() || '';
  const cast: CastMemberSpec[] | undefined = charUri
    ? [
        {
          id: character?.id || 'cast-recovered-1',
          name: character?.name?.trim() || 'ตัวละครหลัก',
          visualSource: 'saved',
          ...(character?.id ? { characterId: character.id } : {}),
          imageUrl: charUri,
          referenceTraits: ['face', 'hair', 'body'],
          voiceSource: resolvedVoice ? 'voice_reference' : 'ai',
          ...(resolvedVoice ? { audioUrl: resolvedVoice } : {}),
        },
      ]
    : undefined;

  return {
    projectId: project.id,
    productTitle: project.productTitle,
    productFacts: [],
    unknowns: [],
    brief: project.brief ?? '',
    format: project.format || VIDEO_FORMAT,
    character: cast
      ? `${cast[0].name} (saved)`
      : 'AI-designed character',
    productImages: project.referenceImages ?? [],
    durationSeconds: 15,
    archetype: 'presenter',
    ...(charUri ? { characterImageUrl: charUri } : {}),
    ...(resolvedVoice ? { voiceAudioUrl: resolvedVoice } : {}),
    ...(cast ? { cast } : {}),
    ...(charUri || resolvedVoice ? { voiceMode: 'character' as const } : {}),
  };
}

export async function generateVideoPrompt(
  input: GeneratePromptInput,
  signal?: AbortSignal,
): Promise<VideoPromptPlan> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${input.projectId}/prompt`,
    {
      productTitle: input.productTitle,
      productFacts: input.productFacts,
      unknowns: input.unknowns,
      brief: input.brief,
      format: input.format,
      character: input.character,
      ...(input.productImages && input.productImages.length > 0
        ? { productImages: input.productImages }
        : {}),
      ...(input.productImageEdits && input.productImageEdits.length > 0
        ? { productImageEdits: input.productImageEdits }
        : {}),
      ...(input.durationSeconds !== undefined ? { durationSeconds: input.durationSeconds } : {}),
      ...(input.characterImageUrl ? { characterImageUrl: input.characterImageUrl } : {}),
      ...(input.voiceAudioUrl ? { voiceAudioUrl: input.voiceAudioUrl } : {}),
      ...(input.secondaryVoiceAudioUrl ? { secondaryVoiceAudioUrl: input.secondaryVoiceAudioUrl } : {}),
      ...(input.voiceMode ? { voiceMode: input.voiceMode } : {}),
      ...(input.cast !== undefined ? { cast: input.cast } : {}),
      ...(input.clipAudio !== undefined ? { clipAudio: input.clipAudio } : {}),
      ...(input.presetId ? { presetId: input.presetId } : {}),
      ...(input.archetype ? { archetype: input.archetype } : {}),
      ...(input.videoReferences && input.videoReferences.length > 0
        ? { videoReferences: input.videoReferences }
        : {}),
      ...(input.sceneImageUrl ? { sceneImageUrl: input.sceneImageUrl } : {}),
      ...(input.sceneDescription?.trim()
        ? { sceneDescription: input.sceneDescription.trim() }
        : {}),
    },
    signal,
  );
  return parseVideoPromptPlan(data);
}

export async function editPromptComponent(input: {
  projectId: string;
  componentId: string;
  content: string;
  expectedVersion: number;
}): Promise<Record<string, unknown>> {
  return api.patch<Record<string, unknown>>(
    `/v1/projects/${input.projectId}/prompt/components/${input.componentId}`,
    { content: input.content, expectedVersion: input.expectedVersion },
  );
}

export async function refineVideoPrompt(
  projectId: string,
  feedback: string,
  signal?: AbortSignal,
  options?: {
    productImages?: string[];
    characterImageUrl?: string;
    videoReferences?: VideoReferenceItem[];
  },
): Promise<VideoPromptPlan> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${projectId}/prompt/refine`,
    {
      feedback,
      ...(options?.productImages && options.productImages.length > 0
        ? { productImages: options.productImages }
        : {}),
      ...(options?.characterImageUrl
        ? { characterImageUrl: options.characterImageUrl }
        : {}),
      ...(options?.videoReferences !== undefined
        ? { videoReferences: options.videoReferences }
        : {}),
    },
    signal,
  );
  return parseVideoPromptPlan(data);
}

export async function getCostEstimate(
  input: {
    projectId: string;
    durationSeconds: number;
    resolution: '480p' | '720p';
  },
  signal?: AbortSignal,
): Promise<number> {
  const params = new URLSearchParams({
    durationSeconds: String(input.durationSeconds),
    resolution: input.resolution,
  });
  const data = await api.get<Record<string, unknown>>(
    `/v1/projects/${input.projectId}/estimate?${params.toString()}`,
    signal,
  );
  return Number(data.estimateSatang ?? 0);
}

/// Mirrors backend/internal/domain/prompt.go PromptQAReport.
export interface PromptQAIssueView {
  severity: string;
  category: string;
  shot?: string;
  message: string;
  suggestion?: string;
}

export interface PromptQAReportView {
  projectId: string;
  revision: number;
  status: string;
  summary: string;
  issues: PromptQAIssueView[];
  checkedAt: string;
  cached: boolean;
}

export async function getLatestPrompt(
  projectId: string,
  signal?: AbortSignal,
): Promise<VideoPromptPlan> {
  const data = await api.get<Record<string, unknown>>(
    `/v1/projects/${encodeURIComponent(projectId)}/prompts/latest`,
    signal,
  );
  return parseVideoPromptPlan(data);
}

export async function checkPromptQA(
  projectId: string,
  revision?: number,
  signal?: AbortSignal,
): Promise<PromptQAReportView> {
  const data = await api.post<Record<string, unknown>>(
    `/v1/projects/${encodeURIComponent(projectId)}/prompt/qa-check`,
    revision === undefined ? {} : { revision },
    signal,
  );
  // Go's `omitempty` on PromptQAReport.Issues means a passing report can
  // arrive without the field (or as null) — normalize to an empty array.
  const issues = Array.isArray(data.issues) ? data.issues : [];
  return { ...(data as unknown as PromptQAReportView), issues };
}
