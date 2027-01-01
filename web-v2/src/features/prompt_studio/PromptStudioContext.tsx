import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { formatSatang } from '../../core/utils/money';
import { editPromptComponent, type GeneratePromptInput } from './promptRepository';
import {
  parseVideoPromptPlan,
  emptyVideoPromptPlan,
  type CastMemberSpec,
  type ClipAudioSpec,
  type StoryboardGridStatus,
  type VideoPromptPlan,
  type VideoReferenceItem,
  type VoiceMode,
} from './videoPromptPlan';

function normalizeStudioVoiceMode(raw: string | undefined): VoiceMode {
  if (raw === 'narrator' || raw === 'offscreen') return 'narrator';
  if (raw === 'offscreen_person') return 'offscreen_person';
  if (raw === 'none') return 'none';
  return 'character';
}

interface PromptStudioState {
  plan: VideoPromptPlan;
  revision: number;
  editedComponents: Set<string>;
  componentVersions: Record<string, number>;
  history: VideoPromptPlan[];
  isLoading: boolean;
  promptError: string | null;
  progressStep: number;
  referenceImages: string[];
  characterImageUrl: string | null;
  voiceAudioUrl: string | null;
  secondaryVoiceAudioUrl: string | null;
  voiceMode: VoiceMode;
  cast: CastMemberSpec[];
  clipAudio: ClipAudioSpec | null;
  videoReferences: VideoReferenceItem[];
  pendingProductTitle: string;
  durationSeconds: number;
  resolution: '480p' | '720p';
  lastGenerateInput: GeneratePromptInput | null;
}

interface PromptStudioContextValue extends PromptStudioState {
  canUndo: boolean;
  loadPlan: (
    plan: VideoPromptPlan,
    referenceImages?: string[],
    characterImageUrl?: string | null,
    voiceAudioUrl?: string | null,
    voiceMode?: VoiceMode,
    secondaryVoiceAudioUrl?: string | null,
    videoReferences?: VideoReferenceItem[],
    cast?: CastMemberSpec[],
    clipAudio?: ClipAudioSpec | null,
  ) => void;
  setReferenceImages: (images: string[]) => void;
  setVoiceAudioUrl: (url: string | null) => void;
  setSecondaryVoiceAudioUrl: (url: string | null) => void;
  setVideoReferences: (videos: VideoReferenceItem[]) => void;
  editPromptComponent: (key: string, value: string) => Promise<void>;
  undo: () => void;
  formattedCost: () => string;
  formattedRemaining: (walletSatang: number) => string;
  beginPromptGeneration: (
    referenceImages: string[],
    characterImageUrl?: string | null,
    productTitle?: string,
    voiceAudioUrl?: string | null,
    voiceMode?: VoiceMode,
    secondaryVoiceAudioUrl?: string | null,
    videoReferences?: VideoReferenceItem[],
    cast?: CastMemberSpec[],
    clipAudio?: ClipAudioSpec | null,
  ) => void;
  setProgressStep: (step: number) => void;
  completePromptGeneration: (plan: VideoPromptPlan) => void;
  failPromptGeneration: (error: string) => void;
  clearPromptError: () => void;
  setLastGenerateInput: (input: GeneratePromptInput | null) => void;
  setGenerationSettings: (
    durationSeconds: number,
    resolution: '480p' | '720p',
  ) => void;
  applyPlanUpdate: (nextPlan: VideoPromptPlan) => void;
  syncStoryboardGrid: (patch: {
    url: string;
    status: StoryboardGridStatus;
    model?: string;
    error?: string;
  }) => void;
  updatePromptLocal: (rawPrompt: string) => void;
  registerPromptAbort: (controller: AbortController) => void;
  cancelPromptGeneration: () => void;
}

const defaultVersions: Record<string, number> = {
  concept: 1,
  audience: 1,
  character: 1,
  visual: 1,
  voice_direction: 1,
  hook: 1,
  script: 1,
  audio: 1,
  cta: 1,
};

const PromptStudioContext = createContext<PromptStudioContextValue | null>(
  null,
);

export function PromptStudioProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<PromptStudioState>({
    plan: emptyVideoPromptPlan,
    revision: 1,
    editedComponents: new Set(),
    componentVersions: {},
    history: [],
    isLoading: false,
    promptError: null,
    progressStep: 0,
    referenceImages: [],
    characterImageUrl: null,
    voiceAudioUrl: null,
    secondaryVoiceAudioUrl: null,
    voiceMode: 'character',
    cast: [],
    clipAudio: null,
    videoReferences: [],
    pendingProductTitle: '',
    durationSeconds: 15,
    resolution: '480p',
    lastGenerateInput: null,
  });
  const previewAbortRef = useRef<AbortController | null>(null);

  const stateRef = useRef(state);
  stateRef.current = state;

  const loadPlan = useCallback((
    plan: VideoPromptPlan,
    referenceImages: string[] = [],
    characterImageUrl?: string | null,
    voiceAudioUrl?: string | null,
    voiceMode?: VoiceMode,
    secondaryVoiceAudioUrl?: string | null,
    videoReferences?: VideoReferenceItem[],
    cast?: CastMemberSpec[],
    clipAudio?: ClipAudioSpec | null,
  ) => {
    setState((prev) => ({
      plan,
      revision: plan.revision,
      editedComponents: new Set(),
      componentVersions: { ...defaultVersions },
      history: [],
      isLoading: false,
      promptError: null,
      progressStep: 3,
      referenceImages,
      characterImageUrl:
        characterImageUrl !== undefined ? characterImageUrl : prev.characterImageUrl,
      voiceAudioUrl:
        voiceAudioUrl !== undefined
          ? voiceAudioUrl
          : plan.voiceAudioUrl || prev.voiceAudioUrl,
      secondaryVoiceAudioUrl:
        secondaryVoiceAudioUrl !== undefined
          ? secondaryVoiceAudioUrl
          : plan.secondaryVoiceAudioUrl || prev.secondaryVoiceAudioUrl,
      voiceMode:
        voiceMode !== undefined
          ? normalizeStudioVoiceMode(voiceMode)
          : normalizeStudioVoiceMode(plan.voiceMode),
      cast: cast !== undefined ? cast : plan.cast,
      clipAudio: clipAudio !== undefined ? clipAudio : plan.clipAudio,
      videoReferences:
        videoReferences !== undefined ? videoReferences : plan.videoReferences,
      pendingProductTitle: plan.productTitle,
      durationSeconds:
        plan.targetDurationSeconds >= 2 && plan.targetDurationSeconds <= 45
          ? plan.targetDurationSeconds
          : 15,
      resolution: '480p',
      lastGenerateInput: null,
    }));
  }, []);

  const setReferenceImages = useCallback((images: string[]) => {
    setState((prev) => ({ ...prev, referenceImages: images }));
  }, []);

  const setVoiceAudioUrl = useCallback((url: string | null) => {
    setState((prev) => ({ ...prev, voiceAudioUrl: url }));
  }, []);

  const setSecondaryVoiceAudioUrl = useCallback((url: string | null) => {
    setState((prev) => ({ ...prev, secondaryVoiceAudioUrl: url }));
  }, []);

  const setVideoReferences = useCallback((videos: VideoReferenceItem[]) => {
    setState((prev) => ({ ...prev, videoReferences: videos }));
  }, []);

  const beginPromptGeneration = useCallback((
    referenceImages: string[],
    characterImageUrl?: string | null,
    productTitle?: string,
    voiceAudioUrl?: string | null,
    voiceMode?: VoiceMode,
    secondaryVoiceAudioUrl?: string | null,
    videoReferences?: VideoReferenceItem[],
    cast?: CastMemberSpec[],
    clipAudio?: ClipAudioSpec | null,
  ) => {
    setState((prev) => ({
      ...prev,
      isLoading: true,
      promptError: null,
      progressStep: 0,
      referenceImages,
      characterImageUrl: characterImageUrl ?? null,
      voiceAudioUrl: voiceAudioUrl ?? null,
      secondaryVoiceAudioUrl: secondaryVoiceAudioUrl ?? null,
      voiceMode: normalizeStudioVoiceMode(voiceMode),
      cast: cast ?? [],
      clipAudio: clipAudio ?? null,
      videoReferences: videoReferences ?? [],
      pendingProductTitle: productTitle ?? '',
    }));
  }, []);

  // Registers the AbortController owned by CreateProjectScreen so the cancel
  // button in AiThinkingView can abort the in-flight generateVideoPrompt request.
  const registerPromptAbort = useCallback((controller: AbortController) => {
    previewAbortRef.current = controller;
  }, []);

  const cancelPromptGeneration = useCallback(() => {
    previewAbortRef.current?.abort();
    previewAbortRef.current = null;
  }, []);

  const setProgressStep = useCallback((step: number) => {
    setState((prev) => ({ ...prev, progressStep: step }));
  }, []);

  const completePromptGeneration = useCallback((plan: VideoPromptPlan) => {
    setState((prev) => ({
      plan,
      revision: plan.revision,
      editedComponents: new Set(),
      componentVersions: { ...defaultVersions },
      history: [],
      isLoading: false,
      promptError: null,
      progressStep: 3,
      referenceImages: prev.referenceImages,
      characterImageUrl: prev.characterImageUrl,
      voiceAudioUrl: plan.voiceAudioUrl || prev.voiceAudioUrl,
      secondaryVoiceAudioUrl:
        plan.secondaryVoiceAudioUrl || prev.secondaryVoiceAudioUrl,
      voiceMode: plan.voiceMode ? normalizeStudioVoiceMode(plan.voiceMode) : prev.voiceMode,
      cast: plan.cast.length > 0 ? plan.cast : prev.cast,
      clipAudio: plan.clipAudio ?? prev.clipAudio,
      videoReferences:
        plan.videoReferences.length > 0 ? plan.videoReferences : prev.videoReferences,
      pendingProductTitle: plan.productTitle,
      durationSeconds:
        plan.targetDurationSeconds >= 2 && plan.targetDurationSeconds <= 45
          ? plan.targetDurationSeconds
          : prev.durationSeconds,
      resolution: prev.resolution,
      lastGenerateInput: null,
    }));
  }, []);

  const failPromptGeneration = useCallback((error: string) => {
    setState((prev) => ({
      ...prev,
      isLoading: false,
      promptError: error,
      progressStep: 3,
    }));
  }, []);

  const clearPromptError = useCallback(() => {
    setState((prev) => (prev.promptError === null ? prev : { ...prev, promptError: null }));
  }, []);

  const setLastGenerateInput = useCallback((input: GeneratePromptInput | null) => {
    setState((prev) => ({ ...prev, lastGenerateInput: input }));
  }, []);

  const setGenerationSettings = useCallback((
    durationSeconds: number,
    resolution: '480p' | '720p',
  ) => {
    setState((prev) => ({ ...prev, durationSeconds, resolution }));
  }, []);

  // Pushes the current plan into history so Undo can revert shot edits,
  // raw prompt saves and AI refine results alike.
  const applyPlanUpdate = useCallback((nextPlan: VideoPromptPlan) => {
    setState((prev) => {
      // Skip the history push when the previous plan is already the same
      // revision (e.g. the local edit already pushed it) to avoid duplicate
      // undo entries for a single user action.
      if (prev.plan.revision === nextPlan.revision && prev.plan.videoPrompt === nextPlan.videoPrompt) {
        return { ...prev, plan: nextPlan, revision: nextPlan.revision };
      }
      return {
        ...prev,
        plan: nextPlan,
        revision: nextPlan.revision,
        history: [...prev.history, prev.plan],
      };
    });
  }, []);

  // Updates only Storyboard Grid status fields in-place without pushing Undo
  // history or clobbering concurrent user edits.
  const syncStoryboardGrid = useCallback((patch: {
    url: string;
    status: StoryboardGridStatus;
    model?: string;
    error?: string;
  }) => {
    setState((prev) => {
      if (
        prev.plan.storyboardGridUrl === patch.url &&
        prev.plan.storyboardGridStatus === patch.status &&
        prev.plan.storyboardGridError === (patch.error ?? '') &&
        (patch.model === undefined || prev.plan.storyboardGridModel === patch.model)
      ) {
        return prev;
      }
      return {
        ...prev,
        plan: {
          ...prev.plan,
          storyboardGridUrl: patch.url,
          storyboardGridStatus: patch.status,
          storyboardGridModel: patch.model ?? prev.plan.storyboardGridModel,
          storyboardGridError: patch.error ?? '',
        },
      };
    });
  }, []);

  // Local-only prompt edit (no backend call). Used by the Raw Prompt editor
  // so the Structured View re-parses immediately; Undo history is pushed.
  const updatePromptLocal = useCallback((rawPrompt: string) => {
    setState((prev) => {
      const plan = prev.plan;
      const updated: VideoPromptPlan = { ...plan, videoPrompt: rawPrompt };
      return {
        ...prev,
        plan: updated,
        history: [...prev.history, plan],
      };
    });
  }, []);

  const editPromptComponentAction = useCallback(async (key: string, value: string) => {
    const current = stateRef.current;
    const p = current.plan;
    if (p.projectId.length > 0) {
      try {
        const result = await editPromptComponent({
          projectId: p.projectId,
          componentId: key,
          content: value,
          expectedVersion: current.componentVersions[key] ?? 1,
        });
        const planJson = result.plan as Record<string, unknown> | undefined;
        const component = result.component as Record<string, unknown> | undefined;
        if (planJson) {
          const updated = parseVideoPromptPlan(
            planJson,
            p.estimatedCostSatang,
          );
          setState((prev) => {
            const versions = { ...prev.componentVersions };
            versions[key] =
              Number(component?.version ?? (versions[key] ?? 1) + 1);
            return {
              ...prev,
              plan: updated,
              revision: updated.revision,
              editedComponents: new Set([...prev.editedComponents, key]),
              componentVersions: versions,
              history: [...prev.history, prev.plan],
            };
          });
          return;
        }
      } catch {
        // Fall through to the local edit so the UI stays usable offline.
      }
    }
    setState((prev) => {
      const plan = prev.plan;
      const updated: VideoPromptPlan = {
        ...plan,
        revision: prev.revision + 1,
        concept: key === 'concept' ? value : plan.concept,
        audience: key === 'audience' ? value : plan.audience,
        character: key === 'character' ? value : plan.character,
        visualDirection: key === 'visual' ? value : plan.visualDirection,
        voiceDirection: key === 'voice_direction' ? value : plan.voiceDirection,
        hook: key === 'hook' ? value : plan.hook,
        script: key === 'script' ? value : plan.script,
        audio: key === 'audio' ? value : plan.audio,
        cta: key === 'cta' ? value : plan.cta,
      };
      const versions = { ...prev.componentVersions };
      versions[key] = (versions[key] ?? 1) + 1;
      return {
        ...prev,
        plan: updated,
        revision: prev.revision + 1,
        editedComponents: new Set([...prev.editedComponents, key]),
        componentVersions: versions,
        history: [...prev.history, plan],
      };
    });
  }, []);

  const undo = useCallback(() => {
    setState((prev) => {
      if (prev.history.length === 0) return prev;
      const previous = prev.history[prev.history.length - 1];
      const versions = { ...prev.componentVersions };
      for (const key of prev.editedComponents) {
        const v = versions[key];
        if (v !== undefined && v > 1) versions[key] = v - 1;
      }
      return {
        ...prev,
        plan: previous,
        revision: previous.revision,
        componentVersions: versions,
        history: prev.history.slice(0, -1),
      };
    });
  }, []);

  const value = useMemo<PromptStudioContextValue>(() => {
    return {
      ...state,
      canUndo: state.history.length > 0,
      loadPlan,
      setReferenceImages,
      setVoiceAudioUrl,
      setSecondaryVoiceAudioUrl,
      setVideoReferences,
      editPromptComponent: editPromptComponentAction,
      undo,
      formattedCost: () => formatSatang(state.plan.estimatedCostSatang),
      formattedRemaining: (walletSatang: number) =>
        formatSatang(walletSatang - state.plan.estimatedCostSatang),
      beginPromptGeneration,
      setProgressStep,
      completePromptGeneration,
      failPromptGeneration,
      clearPromptError,
      setLastGenerateInput,
      setGenerationSettings,
      applyPlanUpdate,
      syncStoryboardGrid,
      updatePromptLocal,
      registerPromptAbort,
      cancelPromptGeneration,
    };
  }, [
    state,
    loadPlan,
    setReferenceImages,
    setVoiceAudioUrl,
    setSecondaryVoiceAudioUrl,
    setVideoReferences,
    editPromptComponentAction,
    undo,
    beginPromptGeneration,
    setProgressStep,
    completePromptGeneration,
    failPromptGeneration,
    clearPromptError,
    setLastGenerateInput,
    setGenerationSettings,
    applyPlanUpdate,
    syncStoryboardGrid,
    updatePromptLocal,
    registerPromptAbort,
    cancelPromptGeneration,
  ]);

  return (
    <PromptStudioContext.Provider value={value}>
      {children}
    </PromptStudioContext.Provider>
  );
}

/**
 * Resolves the product title shown while the AI is thinking. Returns the
 * trimmed pending title only — never falls back to the mock plan title.
 */
export function resolveThinkingProductTitle(pendingProductTitle: string): string {
  return pendingProductTitle.trim();
}

export function usePromptStudio(): PromptStudioContextValue {
  const ctx = useContext(PromptStudioContext);
  if (!ctx) {
    throw new Error('usePromptStudio must be used within PromptStudioProvider');
  }
  return ctx;
}
