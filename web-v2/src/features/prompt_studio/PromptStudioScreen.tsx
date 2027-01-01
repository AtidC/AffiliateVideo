import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { prepareVoiceAudioWav } from '../../core/audio/wavEncoder';
import { formatSatang } from '../../core/utils/money';
import { Button, Icon, LoadingState } from '../../shared/ui';
import { getCharacter } from '../characters/charactersRepository';
import { MAX_PRODUCT_IMAGES, MAX_REFERENCE_VIDEOS } from '../create_project/createProjectRules';
import type { RestoreFromPlanPayload } from '../create_project/createWizardDraft';
import {
  uploadAudioViaPresignedUrl,
  uploadImageViaPresignedUrl,
  uploadVideoViaPresignedUrl,
} from '../create_project/uploadApi';
import { getProject, updateProject, updateProjectReferences, type ProjectSummary } from '../projects/projectsRepository';
import { useWallet } from '../wallet/WalletContext';
import { AiThinkingView } from './components/AiThinkingView';
import { RawPromptEditor } from './components/RawPromptEditor';
import { ReferenceListStrip } from './components/ReferenceListStrip';
import { ReferenceMappingBar } from './components/ReferenceMappingBar';
import { ShotTimeline } from './components/ShotTimeline';
import { StoryboardGridCard } from './components/StoryboardGridCard';
import { hasBlockingLintError, runPromptLint } from './lint/promptLint';
import {
  buildShotsFromScenes,
  parseHappyWanPrompt,
  updateShotInPrompt,
} from './parser/happyWanPromptParser';
import {
  buildRecoveryPromptInput,
  checkPromptQA,
  editPromptComponent,
  generateVideoPrompt,
  getCostEstimate,
  getLatestPrompt,
  refineVideoPrompt,
  type PromptQAReportView,
} from './promptRepository';
import { resolveThinkingProductTitle, usePromptStudio } from './PromptStudioContext';
import {
  VIDEO_PURPOSE_LABELS,
  buildDeterministicReferences,
  formatSecondsMMSS,
  parseMMSS,
  parseVideoPromptPlan,
  type ShotBeat,
  type VideoReferenceItem,
  type VideoReferencePurpose,
} from './videoPromptPlan';

export function PromptStudioScreen() {
  const navigate = useNavigate();
  const { projectId: routeProjectId } = useParams();
  const preview = usePromptStudio();
  const {
    wallet,
    loading: walletLoading,
    error: walletError,
    refresh: refreshWallet,
  } = useWallet();
  const { plan } = preview;

  const [showRaw, setShowRaw] = useState(false);
  const [sheetMode, setSheetMode] = useState<'none' | 'references' | 'advanced'>('none');
  const [estimateSatang, setEstimateSatang] = useState(plan.estimatedCostSatang);
  const [estimateReady, setEstimateReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refineInput, setRefineInput] = useState('');
  const [refining, setRefining] = useState(false);
  const [refineElapsed, setRefineElapsed] = useState(0);
  const [actionError, setActionError] = useState<string | null>(null);
  const [hydrating, setHydrating] = useState(false);
  const [hydrationError, setHydrationError] = useState<string | null>(null);
  const [qaReport, setQaReport] = useState<PromptQAReportView | null>(null);
  const [qaError, setQaError] = useState<string | null>(null);
  const [qaChecking, setQaChecking] = useState(false);
  const [uploadingImages, setUploadingImages] = useState(false);
  const [imagesDirty, setImagesDirty] = useState(false);
  const [uploadingVideos, setUploadingVideos] = useState(false);
  const [videosDirty, setVideosDirty] = useState(false);
  const [uploadingVoice, setUploadingVoice] = useState(false);
  const [uploadingSecondaryVoice, setUploadingSecondaryVoice] = useState(false);
  const [voiceDirDraft, setVoiceDirDraft] = useState('');
  const [savingVoiceDir, setSavingVoiceDir] = useState(false);
  const [savingRefCode, setSavingRefCode] = useState<string | null>(null);
  const [skipGridWait, setSkipGridWait] = useState(false);
  const [recoveryProject, setRecoveryProject] = useState<{
    project: ProjectSummary;
    charUri: string | null;
    charVoiceUri: string | null;
    charName: string;
  } | null>(null);
  const [retryingPrompt, setRetryingPrompt] = useState(false);

  const videoInputRef = useRef<HTMLInputElement | null>(null);
  const voiceInputRef = useRef<HTMLInputElement | null>(null);
  const secondaryVoiceInputRef = useRef<HTMLInputElement | null>(null);
  const refineAbortRef = useRef<AbortController | null>(null);
  const refineTimerRef = useRef<number | null>(null);
  const qaAbortRef = useRef<AbortController | null>(null);
  const checkedProjectKeyRef = useRef<string | null>(null);

  const parsed = useMemo(() => parseHappyWanPrompt(plan.videoPrompt), [plan.videoPrompt]);

  const effectiveShots = useMemo(() => {
    if (plan.shots.length > 0) {
      return plan.shots.map((shot) => ({
        index: shot.index,
        label: `Shot ${shot.index}`,
        range: `${shot.startSec.toFixed(1)}–${shot.endSec.toFixed(1)}s`,
        tag: shot.tag ?? '',
        startSec: shot.startSec,
        endSec: shot.endSec,
        framing: '',
        action: shot.action ?? '',
        camera: shot.camera ?? '',
        dialogue: shot.dialogue ?? '',
        audio: shot.audio ?? '',
        beats: shot.beats,
        rawBlock: shot.action ?? '',
      }));
    }
    if (parsed.shots.length > 0) return parsed.shots;
    return buildShotsFromScenes(plan.scenes, plan.audio);
  }, [plan.shots, parsed.shots, plan.scenes, plan.audio]);

  const noSpeech =
    plan.clipAudio?.noSpeech === true ||
    preview.clipAudio?.noSpeech === true ||
    preview.voiceMode === 'none' ||
    plan.voiceMode === 'none';

  const speakerSuggestions = useMemo(() => {
    const seen = new Set<string>();
    const names: string[] = [];
    for (const candidate of [
      ...plan.characters.map((c) => c.name),
      ...preview.cast.map((c) => c.name),
    ]) {
      const trimmed = candidate.trim();
      if (trimmed && !seen.has(trimmed)) {
        seen.add(trimmed);
        names.push(trimmed);
      }
    }
    return names;
  }, [plan.characters, preview.cast]);

  const hasCompiledRawPrompt =
    plan.stage === 'compiled' ||
    (plan.stage === '' && plan.videoPrompt.trim().length > 0);

  const mappingImages = useMemo(
    () =>
      preview.characterImageUrl
        ? [...preview.referenceImages, preview.characterImageUrl]
        : preview.referenceImages,
    [preview.referenceImages, preview.characterImageUrl],
  );

  const handleBackToStyle = useCallback(() => {
    const projectId = plan.projectId || routeProjectId || '';
    const restoreFromPlan: RestoreFromPlanPayload = {
      projectId,
      productTitle:
        recoveryProject?.project.productTitle ||
        plan.productTitle ||
        preview.pendingProductTitle ||
        '',
      productImages:
        preview.referenceImages.length > 0
          ? preview.referenceImages
          : recoveryProject?.project.referenceImages ?? [],
      characterImageUrl: preview.characterImageUrl ?? recoveryProject?.charUri ?? null,
      cast: preview.cast.length > 0 ? preview.cast : plan.cast,
      clipAudio: preview.clipAudio ?? plan.clipAudio,
      videoReferences:
        preview.videoReferences.length > 0 ? preview.videoReferences : plan.videoReferences,
      sceneImageUrl: plan.sceneImageUrl,
      sceneDescription: plan.sceneDescription,
      presetId: plan.presetId,
      durationSeconds: preview.durationSeconds,
      brief: recoveryProject?.project.brief ?? preview.lastGenerateInput?.brief ?? '',
    };
    navigate('/create', {
      state: {
        step: 2,
        fromPromptProjectId: projectId,
        restoreFromPlan,
      },
    });
  }, [plan, routeProjectId, recoveryProject, preview, navigate]);

  useEffect(() => {
    setVoiceDirDraft(plan.voiceDirection);
  }, [plan.voiceDirection]);

  useEffect(() => {
    if (wallet === null && !walletLoading) {
      void refreshWallet();
    }
    // Intentionally run only on mount / route change to avoid retry loops when backend is offline.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [routeProjectId]);

  useEffect(() => {
    if (!routeProjectId || preview.isLoading) return;
    if (plan.projectId === routeProjectId) {
      const checkKey = `${routeProjectId}:${plan.revision}:${plan.stage}:${plan.storyboardGridStatus}`;
      if ((plan.stage === 'compiled' && plan.storyboardGridStatus !== 'generating') || checkedProjectKeyRef.current === checkKey) return;
      checkedProjectKeyRef.current = checkKey;
      const controller = new AbortController();
      void getLatestPrompt(routeProjectId, controller.signal)
        .then((latestPlan) => {
          if (controller.signal.aborted) return;
          if (
            latestPlan.stage !== plan.stage ||
            latestPlan.revision !== plan.revision ||
            latestPlan.status !== plan.status ||
            latestPlan.videoPrompt !== plan.videoPrompt
          ) {
            preview.loadPlan(latestPlan, preview.referenceImages, preview.characterImageUrl);
          } else if (
            latestPlan.storyboardGridStatus !== plan.storyboardGridStatus ||
            latestPlan.storyboardGridUrl !== plan.storyboardGridUrl ||
            latestPlan.storyboardGridError !== plan.storyboardGridError
          ) {
            preview.syncStoryboardGrid({
              url: latestPlan.storyboardGridUrl,
              status: latestPlan.storyboardGridStatus,
              model: latestPlan.storyboardGridModel,
              error: latestPlan.storyboardGridError,
            });
          }
        })
        .catch(() => {});
      return () => controller.abort();
    }
    checkedProjectKeyRef.current = null;
    const controller = new AbortController();
    setHydrating(true);
    setHydrationError(null);
    setRecoveryProject(null);
    if (preview.lastGenerateInput?.projectId !== routeProjectId) {
      preview.clearPromptError();
    }
    void (async () => {
      try {
        const project = await getProject(routeProjectId, controller.signal);
        let charUri: string | null = null;
        let charVoiceUri: string | null = null;
        let charName = '';
        if (project.characterId) {
          try {
            const ch = await getCharacter(project.characterId, controller.signal);
            charUri = ch.sourceUri || null;
            charVoiceUri = ch.voiceAudioUri || null;
            charName = ch.name || '';
          } catch {
            // non-blocking
          }
        }
        if (controller.signal.aborted) return;
        try {
          const latestPlan = await getLatestPrompt(routeProjectId, controller.signal);
          if (controller.signal.aborted) return;
          const resolvedVoice = project.voiceAudioUrl || latestPlan.voiceAudioUrl || charVoiceUri || null;
          const resolvedMode = latestPlan.voiceMode || 'character';
          checkedProjectKeyRef.current = `${routeProjectId}:${latestPlan.revision}:${latestPlan.stage}:${latestPlan.storyboardGridStatus}`;
          preview.loadPlan(
            latestPlan,
            project.referenceImages ?? [],
            charUri,
            resolvedVoice,
            resolvedMode,
            latestPlan.secondaryVoiceAudioUrl || null,
            latestPlan.videoReferences,
            latestPlan.cast,
            latestPlan.clipAudio,
          );
          setImagesDirty(false);
          setVideosDirty(false);
          setRecoveryProject(null);
          setHydrating(false);
        } catch (promptErr) {
          if (promptErr instanceof DOMException && promptErr.name === 'AbortError') return;
          if (promptErr instanceof ApiException && promptErr.statusCode === 404) {
            setRecoveryProject({ project, charUri, charVoiceUri, charName });
            setHydrating(false);
            return;
          }
          throw promptErr;
        }
      } catch (error) {
        if (error instanceof DOMException && error.name === 'AbortError') return;
        setHydrating(false);
        setHydrationError(error instanceof ApiException ? error.message : 'โหลด Video Prompt ไม่สำเร็จ');
      }
    })();
    return () => controller.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [routeProjectId, preview.isLoading, plan.projectId]);

  useEffect(() => {
    setSkipGridWait(false);
  }, [plan.projectId]);

  useEffect(() => {
    if (!plan.projectId || plan.storyboardGridStatus !== 'generating' || preview.isLoading) {
      return;
    }
    let cancelled = false;
    let activeController: AbortController | null = null;
    const poll = () => {
      activeController?.abort();
      const controller = new AbortController();
      activeController = controller;
      void getLatestPrompt(plan.projectId, controller.signal)
        .then((latestPlan) => {
          if (cancelled || controller.signal.aborted) return;
          preview.syncStoryboardGrid({
            url: latestPlan.storyboardGridUrl,
            status: latestPlan.storyboardGridStatus,
            model: latestPlan.storyboardGridModel,
            error: latestPlan.storyboardGridError,
          });
        })
        .catch(() => {});
    };
    const timer = window.setInterval(poll, 3500);
    return () => {
      cancelled = true;
      activeController?.abort();
      window.clearInterval(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [plan.projectId, plan.storyboardGridStatus, preview.isLoading]);

  useEffect(() => {
    setQaReport(null);
    setQaError(null);
    return () => {
      qaAbortRef.current?.abort();
      qaAbortRef.current = null;
    };
  }, [plan.projectId, plan.revision]);

  useEffect(() => {
    return () => {
      refineAbortRef.current?.abort();
      if (refineTimerRef.current !== null) {
        window.clearInterval(refineTimerRef.current);
        refineTimerRef.current = null;
      }
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    setEstimateReady(false);
    if (plan.projectId.length === 0) {
      setEstimateSatang(0);
      return;
    }
    const controller = new AbortController();
    getCostEstimate(
      {
        projectId: plan.projectId,
        durationSeconds: preview.durationSeconds,
        resolution: preview.resolution,
      },
      controller.signal,
    )
      .then((estimate) => {
        if (!cancelled) {
          setEstimateSatang(estimate);
          setEstimateReady(true);
        }
      })
      .catch((error) => {
        if (cancelled || (error instanceof DOMException && error.name === 'AbortError')) return;
        setActionError(error instanceof ApiException ? error.message : 'คำนวณราคาไม่สำเร็จ');
      });
    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [plan.projectId, plan.estimatedCostSatang, preview.durationSeconds, preview.resolution]);

  const lintResult = useMemo(
    () =>
      runPromptLint({
        rawPrompt: plan.videoPrompt,
        parsed,
        shots: effectiveShots,
        referenceCount: preview.referenceImages.length,
        durationSeconds: preview.durationSeconds,
        hasCharacterImage: Boolean(preview.characterImageUrl),
        videoReferenceCount: preview.videoReferences.length,
      }),
    [plan.videoPrompt, parsed, effectiveShots, preview.referenceImages.length, preview.durationSeconds, preview.characterImageUrl, preview.videoReferences.length],
  );

  const cancelThinking = useCallback(() => {
    preview.cancelPromptGeneration();
    preview.failPromptGeneration('ยกเลิกการสร้าง Prompt แล้ว');
    handleBackToStyle();
  }, [preview, handleBackToStyle]);

  const handleRetryGenerate = useCallback(async () => {
    if (retryingPrompt || !routeProjectId) return;
    const input =
      preview.lastGenerateInput?.projectId === routeProjectId
        ? preview.lastGenerateInput
        : recoveryProject
          ? buildRecoveryPromptInput(
              recoveryProject.project,
              recoveryProject.project.characterId
                ? {
                    id: recoveryProject.project.characterId,
                    name: recoveryProject.charName,
                    sourceUri: recoveryProject.charUri ?? undefined,
                    voiceAudioUri: recoveryProject.charVoiceUri ?? undefined,
                  }
                : null,
            )
          : null;
    if (!input) return;
    setRetryingPrompt(true);
    setHydrationError(null);
    const controller = new AbortController();
    preview.registerPromptAbort(controller);
    preview.setLastGenerateInput(input);
    preview.beginPromptGeneration(
      input.productImages ?? [],
      input.characterImageUrl ?? null,
      input.productTitle,
      input.voiceAudioUrl ?? null,
      input.voiceMode,
      input.secondaryVoiceAudioUrl ?? null,
      input.videoReferences,
      input.cast,
      input.clipAudio ?? null,
    );
    try {
      const nextPlan = await generateVideoPrompt(input, controller.signal);
      setRecoveryProject(null);
      preview.completePromptGeneration(nextPlan);
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') return;
      preview.failPromptGeneration(
        error instanceof ApiException ? error.message : 'สร้าง Video Prompt ไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setRetryingPrompt(false);
    }
  }, [retryingPrompt, routeProjectId, preview, recoveryProject]);

  if (preview.isLoading) {
    return (
      <div className="m-scroll">
        <AiThinkingView
          referenceImages={preview.referenceImages}
          productTitle={resolveThinkingProductTitle(preview.pendingProductTitle)}
          onCancel={cancelThinking}
        />
      </div>
    );
  }

  if (hydrating) {
    return (
      <div className="m-scroll">
        <LoadingState label="กำลังโหลด Storyboard..." />
      </div>
    );
  }

  if (recoveryProject || hydrationError || preview.promptError) {
    const canRetry = Boolean(
      recoveryProject ||
        (routeProjectId && preview.lastGenerateInput?.projectId === routeProjectId),
    );
    const errorMsg = hydrationError || preview.promptError;
    const thumb = recoveryProject?.project.referenceImages?.[0] ?? preview.referenceImages[0] ?? '';
    const title = recoveryProject?.project.productTitle || preview.pendingProductTitle;
    return (
      <div className="m-screen">
        <header className="m-topbar">
          <button
            type="button"
            className="m-icon-btn plain"
            aria-label="กลับไปหน้าสไตล์"
            onClick={handleBackToStyle}
          >
            <Icon name="chevronLeft" size={20} />
          </button>
          <span className="m-topbar-title">Storyboard</span>
          <span style={{ width: 34 }} />
        </header>
        <div className="m-scroll">
          <div className="m-sync-card" style={{ flexDirection: 'column', alignItems: 'flex-start', gap: 10 }}>
            {(thumb || title) && (
              <div style={{ display: 'flex', alignItems: 'center', gap: 10, width: '100%' }}>
                {thumb && (
                  <img
                    src={thumb}
                    alt={title || 'สินค้า'}
                    className="m-sync-thumb"
                    style={{ width: 52, height: 52 }}
                  />
                )}
                {title && (
                  <strong style={{ fontSize: 13.5, lineHeight: 1.35, color: '#f5f5f7' }}>
                    {title}
                  </strong>
                )}
              </div>
            )}
            <strong>
              {errorMsg ? 'สร้าง Storyboard ไม่สำเร็จ' : 'ยังไม่มี Storyboard สำหรับโปรเจกต์นี้'}
            </strong>
            <p className="m-hint" style={{ margin: 0 }}>
              {errorMsg || 'กด “ลองสร้างบทใหม่” เพื่อให้ AI สร้าง Storyboard และ Storyboard Grid จากข้อมูลโปรเจกต์เดิม'}
            </p>
            <div style={{ display: 'flex', gap: 8, width: '100%' }}>
              {canRetry && (
                <button
                  type="button"
                  className="m-pill-btn primary"
                  disabled={retryingPrompt}
                  onClick={() => void handleRetryGenerate()}
                >
                  <Icon name="sparkles" size={14} />
                  {retryingPrompt ? 'กำลังสร้าง...' : 'ลองสร้างบทใหม่'}
                </button>
              )}
              <button type="button" className="m-pill-btn" onClick={() => navigate('/videos')}>
                กลับคลัง
              </button>
            </div>
          </div>
        </div>
      </div>
    );
  }

  async function saveRawPrompt(nextContent: string) {
    setBusy(true);
    setActionError(null);
    try {
      const result = await editPromptComponent({
        projectId: plan.projectId,
        componentId: 'video_prompt',
        content: nextContent,
        expectedVersion: 0,
      });
      const planJson = result.plan as Record<string, unknown> | undefined;
      if (planJson) preview.applyPlanUpdate(parseVideoPromptPlan(planJson, estimateSatang));
    } catch (error) {
      setActionError(error instanceof ApiException ? error.message : 'บันทึก Prompt ไม่สำเร็จ');
    } finally {
      setBusy(false);
    }
  }

  function saveShot(
    shotIndex: number,
    patch: { beats?: ShotBeat[]; action?: string; dialogue?: string; camera?: string },
  ) {
    if (plan.shots.length > 0 && plan.projectId.length > 0) {
      setBusy(true);
      setActionError(null);
      const payload = patch.beats !== undefined ? { beats: patch.beats } : patch;
      void editPromptComponent({
        projectId: plan.projectId,
        componentId: `shot-${shotIndex}`,
        content: JSON.stringify(payload),
        expectedVersion: 0,
      })
        .then((result) => {
          const planJson = result.plan as Record<string, unknown> | undefined;
          if (planJson) preview.applyPlanUpdate(parseVideoPromptPlan(planJson, estimateSatang));
        })
        .catch((error) => {
          setActionError(error instanceof ApiException ? error.message : 'บันทึกช็อตไม่สำเร็จ');
        })
        .finally(() => setBusy(false));
      return;
    }
    const fallbackPatch: { action?: string; dialogue?: string; camera?: string } = {
      action: patch.action,
      dialogue: patch.dialogue,
      camera: patch.camera,
    };
    if (patch.beats && patch.beats.length > 0) {
      const dirs = patch.beats
        .filter((b) => b.type !== 'line' && b.text.trim().length > 0)
        .map((b) => b.text.trim());
      const lines = patch.beats
        .filter((b) => b.type === 'line' && b.text.trim().length > 0)
        .map((b) => b.text.trim());
      if (dirs.length > 0 && fallbackPatch.action === undefined) {
        fallbackPatch.action = dirs.join(' · ');
      }
      if (fallbackPatch.dialogue === undefined) {
        fallbackPatch.dialogue = lines.join(' / ');
      }
    }
    const nextRaw = updateShotInPrompt(plan.videoPrompt, shotIndex, fallbackPatch);
    if (nextRaw === plan.videoPrompt) return;
    preview.updatePromptLocal(nextRaw);
    void saveRawPrompt(nextRaw);
  }

  function startRefine(feedback: string, opts?: { includeImages?: boolean }) {
    const trimmed = feedback.trim();
    if (!trimmed) return;
    refineAbortRef.current?.abort();
    if (refineTimerRef.current !== null) window.clearInterval(refineTimerRef.current);
    const controller = new AbortController();
    refineAbortRef.current = controller;
    setRefining(true);
    setRefineElapsed(0);
    setActionError(null);
    const startedAt = Date.now();
    refineTimerRef.current = window.setInterval(() => setRefineElapsed(Date.now() - startedAt), 1000);
    const shouldIncludeImages = Boolean(opts?.includeImages || imagesDirty);
    const shouldIncludeVideos = Boolean(videosDirty);
    void refineVideoPrompt(
      plan.projectId,
      trimmed,
      controller.signal,
      shouldIncludeImages || shouldIncludeVideos
        ? {
            ...(shouldIncludeImages
              ? { productImages: preview.referenceImages, characterImageUrl: preview.characterImageUrl ?? undefined }
              : {}),
            ...(shouldIncludeVideos ? { videoReferences: preview.videoReferences } : {}),
          }
        : undefined,
    )
      .then((refined) => {
        preview.applyPlanUpdate(refined);
        if (shouldIncludeImages) setImagesDirty(false);
        if (shouldIncludeVideos) setVideosDirty(false);
        setRefineInput('');
      })
      .catch((error) => {
        if (!(error instanceof DOMException && error.name === 'AbortError')) {
          setActionError(error instanceof ApiException ? error.message : 'ให้ AI ปรับไม่สำเร็จ');
        }
      })
      .finally(() => {
        setRefining(false);
        if (refineTimerRef.current !== null) {
          window.clearInterval(refineTimerRef.current);
          refineTimerRef.current = null;
        }
      });
  }

  async function runQACheck() {
    if (qaChecking) return;
    qaAbortRef.current?.abort();
    const controller = new AbortController();
    qaAbortRef.current = controller;
    setQaChecking(true);
    setQaError(null);
    try {
      setQaReport(await checkPromptQA(plan.projectId, plan.revision, controller.signal));
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') return;
      setQaError(error instanceof ApiException ? error.message : 'ตรวจ QA ไม่สำเร็จ');
    } finally {
      setQaChecking(false);
    }
  }

  async function handleAddReferenceImages(files: File[]) {
    if (files.length === 0 || uploadingImages || plan.projectId.length === 0) return;
    const remaining = Math.max(0, MAX_PRODUCT_IMAGES - preview.referenceImages.length);
    if (remaining === 0) return;
    setUploadingImages(true);
    try {
      const uploaded = await Promise.all(
        files.slice(0, remaining).map((file) => uploadImageViaPresignedUrl(file, file.type || 'image/jpeg')),
      );
      const nextImages = [...preview.referenceImages, ...uploaded];
      await updateProjectReferences(plan.projectId, nextImages);
      preview.setReferenceImages(nextImages);
      setImagesDirty(true);
    } catch (error) {
      setActionError(error instanceof Error ? error.message : 'เพิ่มรูปไม่สำเร็จ');
    } finally {
      setUploadingImages(false);
    }
  }

  async function handleRemoveReferenceImage(index: number) {
    if (uploadingImages || preview.referenceImages.length <= 1) return;
    const nextImages = preview.referenceImages.filter((_, i) => i !== index);
    setUploadingImages(true);
    try {
      await updateProjectReferences(plan.projectId, nextImages);
      preview.setReferenceImages(nextImages);
      setImagesDirty(true);
    } catch (error) {
      setActionError(error instanceof ApiException ? error.message : 'ลบรูปไม่สำเร็จ');
    } finally {
      setUploadingImages(false);
    }
  }

  async function handleVoiceAudioUpload(file: File | undefined) {
    if (voiceInputRef.current) voiceInputRef.current.value = '';
    if (!file || uploadingVoice) return;
    setUploadingVoice(true);
    try {
      const prepared = await prepareVoiceAudioWav(file);
      const publicUrl = await uploadAudioViaPresignedUrl(prepared.blob);
      await updateProject(plan.projectId, { voiceAudioUrl: publicUrl });
      preview.setVoiceAudioUrl(publicUrl);
    } catch (error) {
      setActionError(error instanceof Error ? error.message : 'อัปโหลดเสียงไม่สำเร็จ');
    } finally {
      setUploadingVoice(false);
    }
  }

  async function handleSecondaryVoiceAudioUpload(file: File | undefined) {
    if (secondaryVoiceInputRef.current) secondaryVoiceInputRef.current.value = '';
    if (!file || uploadingSecondaryVoice) return;
    setUploadingSecondaryVoice(true);
    try {
      const prepared = await prepareVoiceAudioWav(file);
      const publicUrl = await uploadAudioViaPresignedUrl(prepared.blob);
      preview.setSecondaryVoiceAudioUrl(publicUrl);
    } catch (error) {
      setActionError(error instanceof Error ? error.message : 'อัปโหลดเสียงคนที่ 2 ไม่สำเร็จ');
    } finally {
      setUploadingSecondaryVoice(false);
    }
  }

  async function handleAddStudioVideos(files: FileList | null) {
    if (videoInputRef.current) videoInputRef.current.value = '';
    if (!files || files.length === 0 || uploadingVideos) return;
    const remaining = MAX_REFERENCE_VIDEOS - preview.videoReferences.length;
    if (remaining <= 0) return;
    setUploadingVideos(true);
    try {
      const uploaded: VideoReferenceItem[] = [];
      for (const file of Array.from(files).slice(0, remaining)) {
        const publicUrl = await uploadVideoViaPresignedUrl(file);
        uploaded.push({ url: publicUrl, startSec: 0, endSec: 5, purpose: 'demo_action', note: '', timingHint: '' });
      }
      preview.setVideoReferences([...preview.videoReferences, ...uploaded]);
      setVideosDirty(true);
    } catch (error) {
      setActionError(error instanceof Error ? error.message : 'อัปโหลดวิดีโออ้างอิงไม่สำเร็จ');
    } finally {
      setUploadingVideos(false);
    }
  }

  async function handleSaveVoiceDirection() {
    const trimmed = voiceDirDraft.trim();
    if (!trimmed || savingVoiceDir) return;
    setSavingVoiceDir(true);
    try {
      await preview.editPromptComponent('voice_direction', trimmed);
    } catch (error) {
      setActionError(error instanceof ApiException ? error.message : 'บันทึกน้ำเสียงไม่สำเร็จ');
    } finally {
      setSavingVoiceDir(false);
    }
  }

  async function handleSaveRefMapping(patch: { code: string; retain: string; ignore: string }) {
    if (!plan.projectId || savingRefCode) return;
    setSavingRefCode(patch.code);
    setActionError(null);
    try {
      const result = await editPromptComponent({
        projectId: plan.projectId,
        componentId: 'reference_mapping',
        content: JSON.stringify(patch),
        expectedVersion: 0,
      });
      const planJson = result.plan as Record<string, unknown> | undefined;
      if (planJson) preview.applyPlanUpdate(parseVideoPromptPlan(planJson, estimateSatang));
    } catch (error) {
      setActionError(error instanceof ApiException ? error.message : 'บันทึก Reference Mapping ไม่สำเร็จ');
    } finally {
      setSavingRefCode(null);
    }
  }

  function confirmGenerate() {
    if (busy) return;
    setActionError(null);
    const references = buildDeterministicReferences({
      productImages: preview.referenceImages,
      characterImageUrl: preview.characterImageUrl,
      sceneImageUrl: plan.sceneImageUrl || null,
      cast: preview.cast.length > 0 ? preview.cast : plan.cast,
      clipAudio: preview.clipAudio ?? plan.clipAudio,
      voiceAudioUrl: preview.voiceAudioUrl,
      secondaryVoiceAudioUrl: preview.secondaryVoiceAudioUrl,
      videoReferences: preview.videoReferences,
    });
    const idempotencyKey = `confirm-${plan.projectId}-${plan.revision}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    navigate(`/projects/${encodeURIComponent(plan.projectId)}/generate`, {
      state: {
        pendingGenerate: {
          projectId: plan.projectId,
          planRevision: plan.revision,
          idempotencyKey,
          aspectRatio: '9:16',
          resolution: preview.resolution,
          generateAudio: true,
          durationSeconds: preview.durationSeconds,
          references,
          productTitle: plan.productTitle || plan.overview || '',
          productThumb: preview.referenceImages[0] ?? '',
        },
      },
    });
  }

  const insufficient = wallet !== null && estimateReady && wallet.availableSatang < estimateSatang;
  const blocked = hasBlockingLintError(lintResult);
  const canConfirm =
    plan.videoPrompt.trim().length > 0 &&
    estimateReady &&
    !busy &&
    !insufficient &&
    wallet !== null &&
    !blocked &&
    !(plan.storyboardGridStatus === 'generating' && !skipGridWait);

  const overviewText =
    plan.overview.trim() || parsed.overview.trim() || plan.concept || plan.productTitle || 'สรุปแนวทางคลิปวิดีโอของคุณ';

  return (
    <div className="m-screen">
      <header className="m-topbar">
        <button
          type="button"
          className="m-icon-btn plain"
          aria-label="ย้อนกลับไปหน้าสไตล์"
          onClick={handleBackToStyle}
        >
          <Icon name="chevronLeft" size={20} />
        </button>
        <div className="m-step-dots" aria-label="ขั้นตอนที่ 3 จาก 3">
          <i className="done" />
          <i className="done" />
          <i className="active" />
        </div>
        <button
          type="button"
          className="m-icon-btn plain"
          aria-label="ขั้นสูง"
          onClick={() => setSheetMode('advanced')}
        >
          <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
            <circle cx="12" cy="5" r="1.8" />
            <circle cx="12" cy="12" r="1.8" />
            <circle cx="12" cy="19" r="1.8" />
          </svg>
        </button>
      </header>

      <div className="m-scroll m-scroll--studio">
        {actionError && (
          <div style={{ margin: '0 14px 8px', padding: '8px 10px', borderRadius: 10, background: 'rgba(255,77,79,0.16)', color: '#ffb3b4', fontSize: 12 }} role="alert">
            {actionError}
          </div>
        )}

        <div className="m-section-head m-sb-section-head">
          ภาพรวมคลิป (Overview)
          <span className="m-sb-badge">
            Rev {plan.revision} · {preview.durationSeconds}s
          </span>
        </div>
        <div className="m-sb-overview">
          <p className="m-sb-overview__text">{overviewText}</p>
        </div>

        <StoryboardGridCard
          url={plan.storyboardGridUrl}
          status={plan.storyboardGridStatus}
          error={plan.storyboardGridError}
          shotCount={effectiveShots.length}
          skipWait={skipGridWait}
          onSkipWait={() => setSkipGridWait(true)}
        />

        {(imagesDirty || videosDirty) && (
          <div style={{ margin: '0 14px 8px', display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, padding: '8px 10px', borderRadius: 10, background: 'rgba(255,196,0,0.14)', fontSize: 11.5 }}>
            <span>มีการเปลี่ยนสื่ออ้างอิง</span>
            <button
              type="button"
              className="m-pill-btn primary"
              style={{ height: 26, fontSize: 11 }}
              disabled={refining}
              onClick={() =>
                startRefine('อัปเดต Reference Mapping และช็อตให้ตรงกับสื่ออ้างอิงล่าสุดทั้งหมด', {
                  includeImages: imagesDirty,
                })
              }
            >
              อัปเดต Prompt
            </button>
          </div>
        )}

        <ReferenceListStrip
          productImages={preview.referenceImages}
          characterImageUrl={preview.characterImageUrl}
          sceneImageUrl={plan.sceneImageUrl || null}
          cast={preview.cast.length > 0 ? preview.cast : plan.cast}
          clipAudio={preview.clipAudio ?? plan.clipAudio}
          voiceAudioUrl={preview.voiceAudioUrl}
          secondaryVoiceAudioUrl={preview.secondaryVoiceAudioUrl}
          videoReferences={preview.videoReferences}
          mappings={
            plan.referenceMappings.length > 0
              ? plan.referenceMappings.map((m) => ({
                  code: m.code,
                  role: m.role ?? '',
                  retain: m.retain,
                  ignore: m.ignore ?? '',
                }))
              : parsed.refMappings
          }
          onManage={() => setSheetMode('references')}
        />

        {effectiveShots.length > 0 ? (
          <ShotTimeline
            shots={effectiveShots}
            noSpeech={noSpeech}
            speakerSuggestions={speakerSuggestions}
            onSaveShot={saveShot}
          />
        ) : (
          <section className="m-storyboard" aria-label="Shot List">
            <div className="m-section-head m-sb-section-head">
              <span>Shot List</span>
            </div>
            <div className="m-sync-card" style={{ margin: '0 14px', flexDirection: 'column', alignItems: 'flex-start' }}>
              <span className="m-hint" style={{ margin: 0 }}>ไม่พบช็อตมาตรฐาน — กด ⋮ มุมขวาบนเพื่อดู Raw Prompt</span>
            </div>
          </section>
        )}
      </div>

      <div className="m-sticky-cta">
        <div className="m-refine-row">
          <input
            type="text"
            className="m-field-input"
            placeholder="สั่ง AI ปรับ เช่น ตลกขึ้น, พูดสั้นลง"
            value={refineInput}
            onChange={(e) => setRefineInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !refining) startRefine(refineInput);
            }}
          />
          {refining ? (
            <button
              type="button"
              className="m-pill-btn"
              style={{ height: 36, flexShrink: 0 }}
              onClick={() => refineAbortRef.current?.abort()}
            >
              ยกเลิก ({Math.round(refineElapsed / 1000)}s)
            </button>
          ) : (
            <button
              type="button"
              className="m-pill-btn"
              style={{ height: 36, flexShrink: 0 }}
              disabled={!refineInput.trim()}
              onClick={() => startRefine(refineInput)}
            >
              AI ปรับ
            </button>
          )}
        </div>

        <div className="m-cost-controls">
          <div className="m-res-pills" role="radiogroup" aria-label="ความละเอียด">
            <button
              type="button"
              className={preview.resolution === '480p' ? 'active' : ''}
              onClick={() => preview.setGenerationSettings(preview.durationSeconds, '480p')}
            >
              480p
            </button>
            <button
              type="button"
              className={preview.resolution === '720p' ? 'active' : ''}
              onClick={() => preview.setGenerationSettings(preview.durationSeconds, '720p')}
            >
              720p
            </button>
          </div>

          <div className="m-dur-stepper">
            <button
              type="button"
              aria-label="ลดความยาว"
              onClick={() => preview.setGenerationSettings(Math.max(2, preview.durationSeconds - 1), preview.resolution)}
            >
              −
            </button>
            <span>{preview.durationSeconds}s</span>
            <button
              type="button"
              aria-label="เพิ่มความยาว"
              onClick={() => preview.setGenerationSettings(Math.min(45, preview.durationSeconds + 1), preview.resolution)}
            >
              +
            </button>
          </div>

          {insufficient ? (
            <button
              type="button"
              style={{ background: 'none', border: 'none', color: '#ff4d4f', fontSize: 12, fontWeight: 700, cursor: 'pointer', padding: 0 }}
              onClick={() => navigate(`/wallet?returnTo=${encodeURIComponent(location.pathname)}`)}
            >
              เติมเงิน ›
            </button>
          ) : wallet !== null ? (
            <span className="m-wallet-inline" aria-label="ยอดเงินคงเหลือ">
              ยอดเงินคงเหลือ{' '}
              <strong className="tabular-nums">
                {formatSatang(wallet.availableSatang)}
              </strong>
            </span>
          ) : walletLoading ? (
            <span className="m-wallet-inline" aria-label="ยอดเงินคงเหลือ">
              ยอดเงินคงเหลือ <strong>กำลังโหลด...</strong>
            </span>
          ) : (
            <button
              type="button"
              className="m-wallet-retry"
              title={walletError ?? 'โหลดยอดเงินไม่สำเร็จ'}
              onClick={() => void refreshWallet()}
            >
              โหลดยอดเงินใหม่ ↻
            </button>
          )}
        </div>

        <button
          type="button"
          className="m-cta-lg"
          data-testid="confirmGenerateButton"
          disabled={!canConfirm}
          onClick={() => void confirmGenerate()}
        >
          {busy
            ? 'กำลังเริ่มสร้าง...'
            : `ยืนยันและเริ่ม Generate${estimateReady ? ` · ${formatSatang(estimateSatang)}` : ''}`}
        </button>
      </div>

      {/* References / Advanced Bottom Sheet */}
      {sheetMode !== 'none' && (
        <div
          className="m-sheet-backdrop"
          onClick={(e) => {
            if (e.target === e.currentTarget) setSheetMode('none');
          }}
        >
          <div className="m-sheet">
            <div className="m-sheet__grab" />
            <div className="m-sheet__head">
              <span>{sheetMode === 'references' ? 'Reference Mapping' : 'ขั้นสูง'}</span>
              <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                {preview.canUndo && (
                  <button type="button" className="m-pill-btn" style={{ height: 28, fontSize: 11 }} onClick={preview.undo}>
                    Undo
                  </button>
                )}
                <button type="button" className="m-icon-btn plain" onClick={() => setSheetMode('none')}>
                  <Icon name="x" size={18} />
                </button>
              </div>
            </div>
            <div className="m-sheet__body">
              {sheetMode === 'references' ? (
                <>
                  <ReferenceMappingBar
                    referenceImages={mappingImages}
                    productImageCount={preview.referenceImages.length}
                    canAddMore={preview.referenceImages.length < MAX_PRODUCT_IMAGES}
                    uploadingImages={uploadingImages}
                    onAddImages={(files) => void handleAddReferenceImages(files)}
                    onRemoveProductImage={(index) => void handleRemoveReferenceImage(index)}
                    onSaveMapping={handleSaveRefMapping}
                    savingCode={savingRefCode}
                    mappings={
                      plan.referenceMappings.length > 0
                        ? plan.referenceMappings.map((m) => ({
                            code: m.code,
                            role: m.role ?? '',
                            retain: m.retain,
                            ignore: m.ignore ?? '',
                          }))
                        : parsed.refMappings
                    }
                  />

                  <input ref={videoInputRef} type="file" accept="video/mp4,.mp4" multiple hidden onChange={(e) => void handleAddStudioVideos(e.target.files)} />
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: 6 }}>
                    <span style={{ fontSize: 12, fontWeight: 700, color: '#9898a0' }}>
                      วิดีโออ้างอิง ({preview.videoReferences.length}/{MAX_REFERENCE_VIDEOS})
                    </span>
                    {preview.videoReferences.length < MAX_REFERENCE_VIDEOS && (
                      <button type="button" className="m-pill-btn" style={{ height: 28, fontSize: 11 }} onClick={() => videoInputRef.current?.click()}>
                        + เพิ่ม .mp4
                      </button>
                    )}
                  </div>
                  {preview.videoReferences.map((vr, idx) => (
                    <div key={`${vr.url}-${idx}`} className="m-sync-card" style={{ flexDirection: 'column', alignItems: 'stretch', gap: 6, marginBottom: 4 }}>
                      <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12 }}>
                        <strong style={{ color: '#ffc400' }}>@Video{idx + 1} · {formatSecondsMMSS(vr.startSec)}–{formatSecondsMMSS(vr.endSec)}</strong>
                        <button
                          type="button"
                          style={{ background: 'none', border: 'none', color: '#ff4d4f', fontSize: 11, cursor: 'pointer' }}
                          onClick={() => {
                            preview.setVideoReferences(preview.videoReferences.filter((_, i) => i !== idx));
                            setVideosDirty(true);
                          }}
                        >
                          ลบ
                        </button>
                      </div>
                      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 6 }}>
                        <input
                          className="m-field-input"
                          defaultValue={formatSecondsMMSS(vr.startSec)}
                          onBlur={(e) => {
                            const sec = parseMMSS(e.target.value);
                            if (sec !== null) {
                              preview.setVideoReferences(preview.videoReferences.map((it, i) => (i === idx ? { ...it, startSec: sec } : it)));
                              setVideosDirty(true);
                            }
                          }}
                        />
                        <input
                          className="m-field-input"
                          defaultValue={formatSecondsMMSS(vr.endSec)}
                          onBlur={(e) => {
                            const sec = parseMMSS(e.target.value);
                            if (sec !== null && sec > vr.startSec) {
                              preview.setVideoReferences(preview.videoReferences.map((it, i) => (i === idx ? { ...it, endSec: sec } : it)));
                              setVideosDirty(true);
                            }
                          }}
                        />
                        <select
                          className="m-field-input"
                          value={vr.purpose}
                          onChange={(e) => {
                            preview.setVideoReferences(preview.videoReferences.map((it, i) => (i === idx ? { ...it, purpose: e.target.value as VideoReferencePurpose } : it)));
                            setVideosDirty(true);
                          }}
                        >
                          {(Object.entries(VIDEO_PURPOSE_LABELS) as Array<[VideoReferencePurpose, string]>).map(([val, label]) => (
                            <option key={val} value={val}>{label}</option>
                          ))}
                        </select>
                      </div>
                    </div>
                  ))}

                  <input ref={voiceInputRef} type="file" accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm" hidden onChange={(e) => void handleVoiceAudioUpload(e.target.files?.[0])} />
                  <input ref={secondaryVoiceInputRef} type="file" accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm" hidden onChange={(e) => void handleSecondaryVoiceAudioUpload(e.target.files?.[0])} />
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: 6 }}>
                    <span style={{ fontSize: 12, fontWeight: 700, color: '#9898a0' }}>เสียงอ้างอิง (@Audio)</span>
                    <button type="button" className="m-pill-btn" style={{ height: 28, fontSize: 11 }} onClick={() => voiceInputRef.current?.click()}>
                      {preview.voiceAudioUrl ? 'เปลี่ยน @Audio1' : '+ @Audio1'}
                    </button>
                  </div>
                  {preview.voiceAudioUrl && <audio controls src={preview.voiceAudioUrl} style={{ width: '100%' }} />}
                </>
              ) : (
                <>
                  <div style={{ fontSize: 12, fontWeight: 700, color: '#9898a0' }}>น้ำเสียง &amp; วิธีการพูด</div>
                  <textarea
                    className="m-field-input"
                    rows={2}
                    value={voiceDirDraft}
                    onChange={(e) => setVoiceDirDraft(e.target.value)}
                    placeholder="เช่น เสียงผู้หญิงอบอุ่น พูดกระชับ"
                  />
                  <Button variant="outline" size="sm" loading={savingVoiceDir} onClick={() => void handleSaveVoiceDirection()}>
                    บันทึกน้ำเสียง
                  </Button>

                  <div className="m-toggle-row" style={{ marginTop: 6 }}>
                    <span style={{ fontSize: 13, fontWeight: 600 }}>AI ตรวจ Physics &amp; Continuity</span>
                    <Button variant="outline" size="sm" loading={qaChecking} onClick={() => void runQACheck()}>
                      ตรวจเลย
                    </Button>
                  </div>
                  {qaError && <div style={{ color: '#ff4d4f', fontSize: 12 }}>{qaError}</div>}
                  {qaReport && (
                    <div className="m-sync-card" style={{ flexDirection: 'column', alignItems: 'stretch', gap: 6, marginBottom: 4 }}>
                      <strong style={{ fontSize: 12 }}>{qaReport.summary}</strong>
                      {qaReport.issues.map((issue, idx) => (
                        <div key={idx} style={{ fontSize: 11.5, color: '#d6d6dc' }}>
                          • {issue.message}
                        </div>
                      ))}
                    </div>
                  )}

                  {hasCompiledRawPrompt && (
                    <>
                      <div className="m-toggle-row">
                        <span style={{ fontSize: 13, fontWeight: 600 }}>แสดง Raw Prompt (English)</span>
                        <button
                          type="button"
                          className={`m-switch${showRaw ? ' on' : ''}`}
                          aria-pressed={showRaw}
                          onClick={() => setShowRaw((v) => !v)}
                        />
                      </div>
                      {showRaw && (
                        <RawPromptEditor
                          value={plan.videoPrompt}
                          onSave={(nextPrompt) => void saveRawPrompt(nextPrompt)}
                          saving={busy}
                        />
                      )}
                    </>
                  )}
                </>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
