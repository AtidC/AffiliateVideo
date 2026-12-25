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
  walletSatang: number;
  revision: number;
  editedComponents: Set<string>;
  componentVersions: Record<string, number>;
  history: CreativePlan[];
  isLoading: boolean;
  previewError: string | null;
  progressStep: number;
  referenceImages: string[];
  durationSeconds: number;
  resolution: '480p' | '720p';
}

interface CreativePreviewContextValue extends CreativePreviewState {
  remainingSatang: number;
  canAfford: boolean;
  canUndo: boolean;
  loadPlan: (plan: CreativePlan, referenceImages?: string[]) => void;
  editComponent: (key: string, value: string) => Promise<void>;
  undo: () => void;
  formattedCost: () => string;
  formattedWallet: () => string;
  formattedRemaining: () => string;
  beginPreview: (referenceImages: string[]) => void;
  setProgressStep: (step: number) => void;
  completePreview: (plan: CreativePlan) => void;
  failPreview: (error: string) => void;
  setGenerationSettings: (
    durationSeconds: number,
    resolution: '480p' | '720p',
  ) => void;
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
    walletSatang: 25000,
    revision: 1,
    editedComponents: new Set(),
    componentVersions: {},
    history: [],
    isLoading: false,
    previewError: null,
    progressStep: 0,
    referenceImages: [],
    durationSeconds: 15,
    resolution: '720p',
  });

  const stateRef = useRef(state);
  stateRef.current = state;

  const loadPlan = useCallback((
    plan: CreativePlan,
    referenceImages: string[] = [],
  ) => {
    setState({
      plan,
      walletSatang: 25000,
      revision: plan.revision,
      editedComponents: new Set(),
      componentVersions: { ...defaultVersions },
      history: [],
      isLoading: false,
      previewError: null,
      progressStep: 3,
      referenceImages,
      durationSeconds: 15,
      resolution: '720p',
    });
  }, []);

  const beginPreview = useCallback((referenceImages: string[]) => {
    setState((prev) => ({
      ...prev,
      isLoading: true,
      previewError: null,
      progressStep: 0,
      referenceImages,
    }));
  }, []);

  const setProgressStep = useCallback((step: number) => {
    setState((prev) => ({ ...prev, progressStep: step }));
  }, []);

  const completePreview = useCallback((plan: CreativePlan) => {
    setState((prev) => ({
      plan,
      walletSatang: 25000,
      revision: plan.revision,
      editedComponents: new Set(),
      componentVersions: { ...defaultVersions },
      history: [],
      isLoading: false,
      previewError: null,
      progressStep: 3,
      referenceImages: prev.referenceImages,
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
    const remainingSatang = state.walletSatang - state.plan.estimatedCostSatang;
    return {
      ...state,
      remainingSatang,
      canAfford: state.walletSatang >= state.plan.estimatedCostSatang,
      canUndo: state.history.length > 0,
      loadPlan,
      editComponent: editComponentAction,
      undo,
      formattedCost: () => formatSatang(state.plan.estimatedCostSatang),
      formattedWallet: () => formatSatang(state.walletSatang),
      formattedRemaining: () => formatSatang(remainingSatang),
      beginPreview,
      setProgressStep,
      completePreview,
      failPreview,
      setGenerationSettings,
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
  ]);

  return (
    <CreativePreviewContext.Provider value={value}>
      {children}
    </CreativePreviewContext.Provider>
  );
}

export function useCreativePreview(): CreativePreviewContextValue {
  const ctx = useContext(CreativePreviewContext);
  if (!ctx) {
    throw new Error('useCreativePreview must be used within CreativePreviewProvider');
  }
  return ctx;
}
