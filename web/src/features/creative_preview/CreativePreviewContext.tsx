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
import { editComponent } from './creativeRepository';
import {
  creativePlanFromJson,
  mockCreativePlan,
  type CreativePlan,
} from './creativePlan';

interface CreativePreviewState {
  plan: CreativePlan;
  revision: number;
  editedComponents: Set<string>;
  componentVersions: Record<string, number>;
  history: CreativePlan[];
  isLoading: boolean;
  previewError: string | null;
  progressStep: number;
  referenceImages: string[];
  characterImageUrl: string | null;
  pendingProductTitle: string;
  durationSeconds: number;
  resolution: '480p' | '720p';
}

interface CreativePreviewContextValue extends CreativePreviewState {
  canUndo: boolean;
  loadPlan: (plan: CreativePlan, referenceImages?: string[]) => void;
  editComponent: (key: string, value: string) => Promise<void>;
  undo: () => void;
  formattedCost: () => string;
  formattedRemaining: (walletSatang: number) => string;
  beginPreview: (
    referenceImages: string[],
    characterImageUrl?: string | null,
    productTitle?: string,
  ) => void;
  setProgressStep: (step: number) => void;
  completePreview: (plan: CreativePlan) => void;
  failPreview: (error: string) => void;
  setGenerationSettings: (
    durationSeconds: number,
    resolution: '480p' | '720p',
  ) => void;
  applyPlanUpdate: (nextPlan: CreativePlan) => void;
  updatePromptLocal: (rawPrompt: string) => void;
  registerPreviewAbort: (controller: AbortController) => void;
  cancelPreview: () => void;
}

const defaultVersions: Record<string, number> = {
  concept: 1,
  audience: 1,
  character: 1,
  visual: 1,
  hook: 1,
  script: 1,
  audio: 1,
  cta: 1,
};

const CreativePreviewContext = createContext<CreativePreviewContextValue | null>(
  null,
);

export function CreativePreviewProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<CreativePreviewState>({
    plan: mockCreativePlan,
    revision: 1,
    editedComponents: new Set(),
    componentVersions: {},
    history: [],
    isLoading: false,
    previewError: null,
    progressStep: 0,
    referenceImages: [],
    characterImageUrl: null,
    pendingProductTitle: '',
    durationSeconds: 15,
    resolution: '720p',
  });
  const previewAbortRef = useRef<AbortController | null>(null);

  const stateRef = useRef(state);
  stateRef.current = state;

  const loadPlan = useCallback((
    plan: CreativePlan,
    referenceImages: string[] = [],
  ) => {
    setState((prev) => ({
      plan,
      revision: plan.revision,
      editedComponents: new Set(),
      componentVersions: { ...defaultVersions },
      history: [],
      isLoading: false,
      previewError: null,
      progressStep: 3,
      referenceImages,
      characterImageUrl: prev.characterImageUrl,
      pendingProductTitle: plan.productTitle,
      durationSeconds: 15,
      resolution: '720p',
    }));
  }, []);

  const beginPreview = useCallback((
    referenceImages: string[],
    characterImageUrl?: string | null,
    productTitle?: string,
  ) => {
    setState((prev) => ({
      ...prev,
      isLoading: true,
      previewError: null,
      progressStep: 0,
      referenceImages,
      characterImageUrl: characterImageUrl ?? null,
      pendingProductTitle: productTitle ?? '',
    }));
  }, []);

  // Registers the AbortController owned by ProductInputScreen so the cancel
  // button in AiThinkingView can abort the in-flight generatePreview request.
  const registerPreviewAbort = useCallback((controller: AbortController) => {
    previewAbortRef.current = controller;
  }, []);

  const cancelPreview = useCallback(() => {
    previewAbortRef.current?.abort();
    previewAbortRef.current = null;
  }, []);

  const setProgressStep = useCallback((step: number) => {
    setState((prev) => ({ ...prev, progressStep: step }));
  }, []);

  const completePreview = useCallback((plan: CreativePlan) => {
    setState((prev) => ({
      plan,
      revision: plan.revision,
      editedComponents: new Set(),
      componentVersions: { ...defaultVersions },
      history: [],
      isLoading: false,
      previewError: null,
      progressStep: 3,
      referenceImages: prev.referenceImages,
      characterImageUrl: prev.characterImageUrl,
      pendingProductTitle: plan.productTitle,
      durationSeconds: prev.durationSeconds,
      resolution: prev.resolution,
    }));
  }, []);

  const failPreview = useCallback((error: string) => {
    setState((prev) => ({
      ...prev,
      isLoading: false,
      previewError: error,
      progressStep: 3,
    }));
  }, []);

  const setGenerationSettings = useCallback((
    durationSeconds: number,
    resolution: '480p' | '720p',
  ) => {
    setState((prev) => ({ ...prev, durationSeconds, resolution }));
  }, []);

  // Pushes the current plan into history so Undo can revert shot edits,
  // raw prompt saves and AI refine results alike.
  const applyPlanUpdate = useCallback((nextPlan: CreativePlan) => {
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

  // Local-only prompt edit (no backend call). Used by the Raw Prompt editor
  // so the Structured View re-parses immediately; Undo history is pushed.
  const updatePromptLocal = useCallback((rawPrompt: string) => {
    setState((prev) => {
      const plan = prev.plan;
      const updated: CreativePlan = { ...plan, videoPrompt: rawPrompt };
      return {
        ...prev,
        plan: updated,
        history: [...prev.history, plan],
      };
    });
  }, []);

  const editComponentAction = useCallback(async (key: string, value: string) => {
    const current = stateRef.current;
    const p = current.plan;
    if (p.projectId.length > 0) {
      try {
        const result = await editComponent({
          projectId: p.projectId,
          componentId: key,
          content: value,
          expectedVersion: current.componentVersions[key] ?? 1,
        });
        const planJson = result.plan as Record<string, unknown> | undefined;
        const component = result.component as Record<string, unknown> | undefined;
        if (planJson) {
          const updated = creativePlanFromJson(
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
      const updated: CreativePlan = {
        ...plan,
        revision: prev.revision + 1,
        concept: key === 'concept' ? value : plan.concept,
        audience: key === 'audience' ? value : plan.audience,
        character: key === 'character' ? value : plan.character,
        visualDirection: key === 'visual' ? value : plan.visualDirection,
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

  const value = useMemo<CreativePreviewContextValue>(() => {
    return {
      ...state,
      canUndo: state.history.length > 0,
      loadPlan,
      editComponent: editComponentAction,
      undo,
      formattedCost: () => formatSatang(state.plan.estimatedCostSatang),
      formattedRemaining: (walletSatang: number) =>
        formatSatang(walletSatang - state.plan.estimatedCostSatang),
      beginPreview,
      setProgressStep,
      completePreview,
      failPreview,
      setGenerationSettings,
      applyPlanUpdate,
      updatePromptLocal,
      registerPreviewAbort,
      cancelPreview,
    };
  }, [
    state,
    loadPlan,
    editComponentAction,
    undo,
    beginPreview,
    setProgressStep,
    completePreview,
    failPreview,
    setGenerationSettings,
    applyPlanUpdate,
    updatePromptLocal,
    registerPreviewAbort,
    cancelPreview,
  ]);

  return (
    <CreativePreviewContext.Provider value={value}>
      {children}
    </CreativePreviewContext.Provider>
  );
}

/**
 * Resolves the product title shown while the AI is thinking. Returns the
 * trimmed pending title only — never falls back to the mock plan title.
 */
export function resolveThinkingProductTitle(pendingProductTitle: string): string {
  return pendingProductTitle.trim();
}

export function useCreativePreview(): CreativePreviewContextValue {
  const ctx = useContext(CreativePreviewContext);
  if (!ctx) {
    throw new Error('useCreativePreview must be used within CreativePreviewProvider');
  }
  return ctx;
}
