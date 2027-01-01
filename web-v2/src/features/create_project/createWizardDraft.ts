import type {
  CastMemberSpec,
  ClipAudioSpec,
  VideoReferenceItem,
} from '../prompt_studio/videoPromptPlan';
import { BRIEF_PRESETS } from './briefPresets';
import {
  DEFAULT_CHARACTER_REFERENCE_TRAITS,
  createDefaultCastMember,
  createDefaultClipAudio,
  type DraftCastMember,
  type DraftClipAudio,
} from './createProjectRules';
import type { ShopeeProduct } from './shopeeClientExtractor';

export interface RestoreFromPlanPayload {
  projectId: string;
  productTitle: string;
  productImages: string[];
  characterImageUrl?: string | null;
  cast?: CastMemberSpec[];
  clipAudio?: ClipAudioSpec | null;
  videoReferences?: VideoReferenceItem[];
  sceneImageUrl?: string;
  sceneDescription?: string;
  presetId?: string;
  durationSeconds?: number;
  brief?: string;
}

export interface CreateWizardDraft {
  projectId: string;
  product: ShopeeProduct | null;
  productTitle: string;
  titleAutoCleaned: boolean;
  selectedImageIndexes: number[];
  brief: string;
  selectedPresetId: string | null;
  briefExpanded: boolean;
  targetDuration: number;
  cast: DraftCastMember[];
  clipAudio: DraftClipAudio;
  videoReferences: VideoReferenceItem[];
  sceneImageUrl: string | null;
  sceneDescription: string;
}

let latestWizardDraft: CreateWizardDraft | null = null;

export function saveCreateWizardDraft(draft: CreateWizardDraft): void {
  latestWizardDraft = {
    ...draft,
    selectedImageIndexes: [...draft.selectedImageIndexes],
    cast: draft.cast.map((m) => ({
      ...m,
      referenceTraits: [...m.referenceTraits],
    })),
    clipAudio: {
      noSpeech: draft.clipAudio.noSpeech,
      narrator: { ...draft.clipAudio.narrator },
      bgm: { ...draft.clipAudio.bgm },
    },
    videoReferences: draft.videoReferences.map((vr) => ({ ...vr })),
  };
}

export function getCreateWizardDraft(projectId?: string | null): CreateWizardDraft | null {
  if (!latestWizardDraft) return null;
  if (projectId && latestWizardDraft.projectId !== projectId) return null;
  return latestWizardDraft;
}

export function clearCreateWizardDraft(): void {
  latestWizardDraft = null;
}

export function hydrateDraftFromPlan(payload: RestoreFromPlanPayload): CreateWizardDraft {
  const images = (payload.productImages ?? []).filter((u) => u.trim().length > 0);
  const preset = payload.presetId
    ? BRIEF_PRESETS.find((p) => p.id === payload.presetId) ?? null
    : null;
  const duration =
    typeof payload.durationSeconds === 'number' &&
    payload.durationSeconds >= 2 &&
    payload.durationSeconds <= 45
      ? payload.durationSeconds
      : 15;

  const cast: DraftCastMember[] =
    payload.cast && payload.cast.length > 0
      ? payload.cast.map((m, idx) =>
          createDefaultCastMember({
            id: m.id || `cast-restored-${idx + 1}`,
            name: m.name || `ตัวละครที่ ${idx + 1}`,
            visualSource: m.visualSource,
            characterId: m.characterId ?? null,
            imageUrl: m.imageUrl ?? null,
            visualTraits: m.visualTraits ?? '',
            referenceTraits:
              m.referenceTraits && m.referenceTraits.length > 0
                ? [...m.referenceTraits]
                : [...DEFAULT_CHARACTER_REFERENCE_TRAITS],
            faceConsent: m.visualSource === 'upload' && Boolean(m.imageUrl),
            voiceSource: m.voiceSource,
            voiceTraits: m.voiceTraits ?? '',
            audioUrl: m.audioUrl ?? null,
            hasNewAudioFile: false,
            voiceConsent: false,
          }),
        )
      : payload.characterImageUrl?.trim()
        ? [
            createDefaultCastMember({
              id: 'cast-restored-1',
              name: 'ตัวละครหลัก',
              visualSource: 'saved',
              imageUrl: payload.characterImageUrl.trim(),
              referenceTraits: [...DEFAULT_CHARACTER_REFERENCE_TRAITS],
              voiceSource: 'ai',
            }),
          ]
        : [
            createDefaultCastMember({
              id: 'cast-default-1',
              name: 'ตัวละครหลัก',
              visualSource: 'ai',
              voiceSource: 'ai',
            }),
          ];

  const clipAudio: DraftClipAudio = payload.clipAudio
    ? createDefaultClipAudio({
        noSpeech: Boolean(payload.clipAudio.noSpeech),
        narrator: {
          enabled: Boolean(payload.clipAudio.narrator?.enabled),
          source: payload.clipAudio.narrator?.source ?? 'ai',
          voiceTraits: payload.clipAudio.narrator?.voiceTraits ?? '',
          audioUrl: payload.clipAudio.narrator?.audioUrl ?? null,
          hasNewAudioFile: false,
          voiceConsent: false,
        },
        bgm: {
          mode: payload.clipAudio.bgm?.mode ?? 'ai',
          prompt: payload.clipAudio.bgm?.prompt ?? '',
          audioUrl: payload.clipAudio.bgm?.audioUrl ?? null,
          hasNewAudioFile: false,
          voiceConsent: false,
        },
      })
    : createDefaultClipAudio();

  const product: ShopeeProduct | null =
    images.length > 0 || payload.productTitle.trim().length > 0
      ? {
          shopId: '',
          itemId: '',
          title: payload.productTitle,
          images,
          media: images.map((url) => ({ hash: url, url })),
        }
      : null;

  return {
    projectId: payload.projectId,
    product,
    productTitle: payload.productTitle,
    titleAutoCleaned: false,
    selectedImageIndexes: images.map((_, idx) => idx),
    brief: payload.brief ?? '',
    selectedPresetId: preset?.id ?? null,
    briefExpanded: Boolean(payload.brief?.trim()),
    targetDuration: duration,
    cast,
    clipAudio,
    videoReferences: (payload.videoReferences ?? []).map((vr) => ({ ...vr })),
    sceneImageUrl: payload.sceneImageUrl?.trim() ? payload.sceneImageUrl.trim() : null,
    sceneDescription: payload.sceneDescription ?? '',
  };
}
