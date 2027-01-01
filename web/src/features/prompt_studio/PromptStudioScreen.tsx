import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { Banner } from '../../shared/ui';
import { Button } from '../../shared/ui';
import { Icon } from '../../shared/ui';
import { LoadingState } from '../../shared/ui';
import {
  checkPromptQA,
  editPromptComponent,
  getCostEstimate,
  getLatestPrompt,
  refineVideoPrompt,
  type PromptQAReportView,
} from './promptRepository';
import { createGenerationRun } from '../generation/generationRepository';
import {
  VIDEO_PURPOSE_LABELS,
  formatSecondsMMSS,
  parseMMSS,
  parseVideoPromptPlan,
  type VideoReferenceItem,
  type VideoReferencePurpose,
} from './videoPromptPlan';
import { resolveThinkingProductTitle, usePromptStudio } from './PromptStudioContext';
import { getCharacter } from '../characters/charactersRepository';
import {
  MAX_PRODUCT_IMAGES,
  MAX_REFERENCE_VIDEOS,
} from '../create_project/createProjectRules';
import { prepareVoiceAudioWav } from '../../core/audio/wavEncoder';
import {
  uploadAudioViaPresignedUrl,
  uploadImageViaPresignedUrl,
  uploadVideoViaPresignedUrl,
} from '../create_project/uploadApi';
import {
  getProject,
  updateProject,
  updateProjectReferences,
} from '../projects/projectsRepository';
import { useWallet } from '../wallet/WalletContext';
import {
  MAX_PROMPT_CHARS,
  buildShotsFromScenes,
  parseHappyWanPrompt,
  updateShotInPrompt,
} from './parser/happyWanPromptParser';
import { runPromptLint, hasBlockingLintError } from './lint/promptLint';
import { AiThinkingView } from './components/AiThinkingView';
import { ReferenceMappingBar } from './components/ReferenceMappingBar';
import { ShotTimeline } from './components/ShotTimeline';
import { RawPromptEditor } from './components/RawPromptEditor';
import { AiRefineBar } from './components/AiRefineBar';
import { CostAndConfirmPanel } from './components/CostAndConfirmPanel';

type StudioMode = 'structured' | 'raw';

export function PromptStudioScreen() {
  const navigate = useNavigate();
  const { projectId: routeProjectId } = useParams();
  const preview = usePromptStudio();
  const { refresh: refreshWallet } = useWallet();
  const { plan } = preview;
  const [mode, setMode] = useState<StudioMode>('structured');
  const [fallbackNoticed, setFallbackNoticed] = useState(false);
  const [estimateSatang, setEstimateSatang] = useState(plan.estimatedCostSatang);
  const [estimateReady, setEstimateReady] = useState(false);
  const [busy, setBusy] = useState(false);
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
  const [editingVoiceDir, setEditingVoiceDir] = useState(false);
  const [voiceDirDraft, setVoiceDirDraft] = useState('');
  const [savingVoiceDir, setSavingVoiceDir] = useState(false);
  const videoInputRef = useRef<HTMLInputElement | null>(null);
  const voiceInputRef = useRef<HTMLInputElement | null>(null);
  const secondaryVoiceInputRef = useRef<HTMLInputElement | null>(null);
  const refineAbortRef = useRef<AbortController | null>(null);
  const refineTimerRef = useRef<number | null>(null);
  const qaAbortRef = useRef<AbortController | null>(null);
  const confirmKeyRef = useRef<string | null>(null);
  const checkedProjectKeyRef = useRef<string | null>(null);

  const parsed = useMemo(
    () => parseHappyWanPrompt(plan.videoPrompt),
    [plan.videoPrompt],
  );

  // Prefer structured plan.shots so Stage 1 Thai storyboards remain visible
  // even after plan.videoPrompt has been compiled to English in Stage 2.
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
        action: shot.action,
        camera: shot.camera,
        dialogue: shot.dialogue ?? '',
        audio: shot.audio ?? '',
        rawBlock: shot.action,
      }));
    }
    if (parsed.shots.length > 0) return parsed.shots;
    return buildShotsFromScenes(plan.scenes, plan.audio);
  }, [plan.shots, parsed.shots, plan.scenes, plan.audio]);

  const hasCompiledRawPrompt =
    plan.stage === 'compiled' ||
    (plan.stage === '' && plan.videoPrompt.trim().length > 0);
  const hasStructuredView = parsed.parsedOk || effectiveShots.length > 0;

  const totalShotSeconds = useMemo(
    () => plan.scenes.reduce((sum, s) => sum + (s.durationSeconds || 0), 0),
    [plan.scenes],
  );

  const mappingImages = useMemo(
    () =>
      preview.characterImageUrl
        ? [...preview.referenceImages, preview.characterImageUrl]
        : preview.referenceImages,
    [preview.referenceImages, preview.characterImageUrl],
  );

  // URL-first hydration (ADR-05): when the route carries a projectId that
  // differs from the in-memory plan, load the project + latest plan from the
  // backend so a page refresh restores the full state.
  useEffect(() => {
    if (!routeProjectId || preview.isLoading) return;
    if (plan.projectId === routeProjectId) {
      // If returning to a cached non-compiled plan in memory, silently re-sync
      // from the backend so a newly compiled/approved revision reveals the
      // Structured / Raw Prompt toggle immediately.
      const checkKey = `${routeProjectId}:${plan.revision}:${plan.stage}`;
      if (plan.stage === 'compiled' || checkedProjectKeyRef.current === checkKey) {
        return;
      }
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
          }
        })
        .catch(() => {
          // Silent background sync: keep the cached plan visible on transient error.
        });
      return () => controller.abort();
    }
    checkedProjectKeyRef.current = null;
    const controller = new AbortController();
    setHydrating(true);
    setHydrationError(null);
    void Promise.all([
      getProject(routeProjectId, controller.signal),
      getLatestPrompt(routeProjectId, controller.signal),
    ])
      .then(async ([project, latestPlan]) => {
        let charUri: string | null = null;
        let charVoiceUri: string | null = null;
        if (project.characterId) {
          try {
            const ch = await getCharacter(project.characterId, controller.signal);
            charUri = ch.sourceUri || null;
            charVoiceUri = ch.voiceAudioUri || null;
          } catch {
            // Non-blocking: still render the prompt if character lookup fails.
          }
        }
        if (controller.signal.aborted) return;
        const resolvedVoice =
          project.voiceAudioUrl || latestPlan.voiceAudioUrl || charVoiceUri || null;
        const resolvedMode: 'character' | 'offscreen' =
          latestPlan.voiceMode === 'offscreen' ? 'offscreen' : 'character';
        preview.loadPlan(
          latestPlan,
          project.referenceImages ?? [],
          charUri,
          resolvedVoice,
          resolvedMode,
          latestPlan.secondaryVoiceAudioUrl || null,
          latestPlan.videoReferences,
        );
        setImagesDirty(false);
        setVideosDirty(false);
        setHydrating(false);
      })
      .catch((error) => {
        if (error instanceof DOMException && error.name === 'AbortError') return;
        setHydrating(false);
        setHydrationError(
          error instanceof ApiException
            ? error.message
            : 'โหลด Video Prompt ไม่สำเร็จ',
        );
      });
    return () => controller.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [routeProjectId, preview.isLoading, plan.projectId]);

  // Layer 2 QA state resets when the plan revision changes; an in-flight
  // QA request for the old revision is aborted so it cannot overwrite the
  // new revision's report.
  useEffect(() => {
    setQaReport(null);
    setQaError(null);
    return () => {
      qaAbortRef.current?.abort();
      qaAbortRef.current = null;
    };
  }, [plan.projectId, plan.revision]);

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
      if (error instanceof ApiException) {
        if (error.statusCode === 501) {
          setQaError('ผู้ให้บริการ AI ยังไม่รองรับการตรวจ Physics & Continuity — ลองอีกครั้งภายหลัง');
        } else if (error.statusCode === 503) {
          setQaError('บริการตรวจ QA ยังไม่พร้อมใช้งาน — ลองอีกครั้งภายหลัง');
        } else {
          setQaError(error.message);
        }
      } else {
        setQaError('ตรวจ QA ไม่สำเร็จ กรุณาลองอีกครั้ง');
      }
    } finally {
      setQaChecking(false);
    }
  }

  // Return to Structured View whenever the current revision has not been compiled yet.
  useEffect(() => {
    if (!hasCompiledRawPrompt && mode === 'raw') {
      setMode('structured');
    }
  }, [hasCompiledRawPrompt, mode]);

  // Graceful fallback: only open Raw Prompt automatically when compiled raw
  // prompt exists and neither Happy Wan prompt text nor plan.scenes provide shot cards.
  useEffect(() => {
    if (preview.isLoading || hydrating || plan.projectId.length === 0) return;
    if (hasCompiledRawPrompt && !hasStructuredView && mode === 'structured') {
      setMode('raw');
      setFallbackNoticed(true);
    }
  }, [preview.isLoading, hydrating, plan.projectId, hasCompiledRawPrompt, hasStructuredView, mode]);

  // Unmount cleanup for the refine request and its timer. Must run on every
  // render (before any early return) to respect the Rules of Hooks.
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
        if (cancelled || (error instanceof DOMException && error.name === 'AbortError')) {
          return;
        }
        setActionError(
          error instanceof ApiException ? error.message : 'คำนวณราคาไม่สำเร็จ',
        );
      });
    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [
    plan.projectId,
    plan.estimatedCostSatang,
    preview.durationSeconds,
    preview.resolution,
  ]);

  const lintResult = useMemo(
    () =>
      runPromptLint({
        rawPrompt: plan.videoPrompt,
        parsed,
        referenceCount: preview.referenceImages.length,
        durationSeconds: preview.durationSeconds,
        hasCharacterImage: Boolean(preview.characterImageUrl),
        videoReferenceCount: preview.videoReferences.length,
      }),
    [
      plan.videoPrompt,
      parsed,
      preview.referenceImages.length,
      preview.durationSeconds,
      preview.characterImageUrl,
    ],
  );

  const cancelThinking = useCallback(() => {
    // Abort the in-flight generateVideoPrompt request registered by
    // CreateProjectScreen, then return to the input form.
    preview.cancelPromptGeneration();
    preview.failPromptGeneration('ยกเลิกการสร้าง Prompt แล้ว');
    navigate('/create');
  }, [preview, navigate]);

  if (preview.isLoading) {
    return (
      <div className="app-content studio studio--thinking">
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
      <div className="app-content studio">
        <LoadingState label="กำลังโหลด Video Prompt จากโปรเจกต์..." />
      </div>
    );
  }

  if (hydrationError) {
    return (
      <div className="app-content studio">
        <div className="ui-card ui-card--pad-md">
          <strong>โหลด Video Prompt ไม่สำเร็จ</strong>
          <p>{hydrationError}</p>
          <Button variant="outline" onClick={() => navigate('/videos')}>
            กลับไปวิดีโอของฉัน
          </Button>
        </div>
      </div>
    );
  }

  if (preview.promptError) {
    return (
      <div className="app-content studio">
        <div className="ui-card ui-card--pad-md">
          <strong>สร้าง Video Prompt ไม่สำเร็จ</strong>
          <p>{preview.promptError}</p>
          <Button variant="outline" onClick={() => navigate('/create')}>
            กลับไปแก้ข้อมูล
          </Button>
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
      if (planJson) {
        preview.applyPlanUpdate(
          parseVideoPromptPlan(planJson, estimateSatang),
        );
      }
    } catch (error) {
      setActionError(
        error instanceof ApiException ? error.message : 'บันทึก Prompt ไม่สำเร็จ',
      );
    } finally {
      setBusy(false);
    }
  }

  function saveShot(
    shotIndex: number,
    patch: { action?: string; dialogue?: string; camera?: string },
  ) {
    // v2.0 plans with structured shots persist directly via shot-N component
    // patches so Thai storyboards stay cleanly editable and invalidate old
    // Stage 2 compiled prompts automatically.
    if (plan.shots.length > 0 && plan.projectId.length > 0) {
      setBusy(true);
      setActionError(null);
      void editPromptComponent({
        projectId: plan.projectId,
        componentId: `shot-${shotIndex}`,
        content: JSON.stringify(patch),
        expectedVersion: 0,
      })
        .then((result) => {
          const planJson = result.plan as Record<string, unknown> | undefined;
          if (planJson) {
            preview.applyPlanUpdate(
              parseVideoPromptPlan(planJson, estimateSatang),
            );
          }
        })
        .catch((error) => {
          setActionError(
            error instanceof ApiException
              ? error.message
              : 'บันทึกช็อตไม่สำเร็จ',
          );
        })
        .finally(() => setBusy(false));
      return;
    }
    const nextRaw = updateShotInPrompt(plan.videoPrompt, shotIndex, patch);
    if (nextRaw === plan.videoPrompt) return;
    // Local edit pushes one undo entry; the backend save reuses the same
    // content so the stale closure can never overwrite the user's edit.
    preview.updatePromptLocal(nextRaw);
    void saveRawPrompt(nextRaw);
  }

  function startRefine(feedback: string, opts?: { includeImages?: boolean }) {
    // Abort any in-flight refine before starting a new one.
    refineAbortRef.current?.abort();
    if (refineTimerRef.current !== null) {
      window.clearInterval(refineTimerRef.current);
      refineTimerRef.current = null;
    }
    const controller = new AbortController();
    refineAbortRef.current = controller;
    setRefining(true);
    setRefineElapsed(0);
    setActionError(null);
    const startedAt = Date.now();
    refineTimerRef.current = window.setInterval(() => {
      setRefineElapsed(Date.now() - startedAt);
    }, 1000);
    const shouldIncludeImages = Boolean(opts?.includeImages || imagesDirty);
    const shouldIncludeVideos = Boolean(videosDirty);
    void refineVideoPrompt(
      plan.projectId,
      feedback,
      controller.signal,
      shouldIncludeImages || shouldIncludeVideos
        ? {
            ...(shouldIncludeImages
              ? {
                  productImages: preview.referenceImages,
                  characterImageUrl: preview.characterImageUrl ?? undefined,
                }
              : {}),
            ...(shouldIncludeVideos
              ? { videoReferences: preview.videoReferences }
              : {}),
          }
        : undefined,
    )
      .then((refined) => {
        preview.applyPlanUpdate(refined);
        if (shouldIncludeImages) setImagesDirty(false);
        if (shouldIncludeVideos) setVideosDirty(false);
        setRefining(false);
        if (refineTimerRef.current !== null) {
          window.clearInterval(refineTimerRef.current);
          refineTimerRef.current = null;
        }
      })
      .catch((error) => {
        if (error instanceof DOMException && error.name === 'AbortError') {
          setRefining(false);
        } else {
          setActionError(
            error instanceof ApiException
              ? error.message
              : 'ให้ AI แก้ Prompt ไม่สำเร็จ',
          );
          setRefining(false);
        }
        if (refineTimerRef.current !== null) {
          window.clearInterval(refineTimerRef.current);
          refineTimerRef.current = null;
        }
      });
  }

  function cancelRefine() {
    refineAbortRef.current?.abort();
    refineAbortRef.current = null;
    setRefining(false);
    if (refineTimerRef.current !== null) {
      window.clearInterval(refineTimerRef.current);
      refineTimerRef.current = null;
    }
  }

  async function handleAddReferenceImages(files: File[]) {
    if (files.length === 0 || uploadingImages || plan.projectId.length === 0) return;
    const remaining = Math.max(0, MAX_PRODUCT_IMAGES - preview.referenceImages.length);
    if (remaining === 0) {
      setActionError(`เลือกรูปสินค้าได้สูงสุด ${MAX_PRODUCT_IMAGES} รูป`);
      return;
    }
    const chosen = files.slice(0, remaining);
    setUploadingImages(true);
    setActionError(null);
    try {
      const uploadedUrls = await Promise.all(
        chosen.map((file) =>
          uploadImageViaPresignedUrl(file, file.type || 'image/jpeg'),
        ),
      );
      const nextImages = [...preview.referenceImages, ...uploadedUrls];
      await updateProjectReferences(plan.projectId, nextImages);
      preview.setReferenceImages(nextImages);
      setImagesDirty(true);
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : error instanceof Error
            ? `เพิ่มรูปสินค้าไม่สำเร็จ: ${error.message}`
            : 'เพิ่มรูปสินค้าไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setUploadingImages(false);
    }
  }

  async function handleRemoveReferenceImage(index: number) {
    if (uploadingImages || plan.projectId.length === 0) return;
    if (preview.referenceImages.length <= 1) {
      setActionError('ต้องมีรูปสินค้าอย่างน้อย 1 รูป');
      return;
    }
    const nextImages = preview.referenceImages.filter((_, i) => i !== index);
    setUploadingImages(true);
    setActionError(null);
    try {
      await updateProjectReferences(plan.projectId, nextImages);
      preview.setReferenceImages(nextImages);
      setImagesDirty(true);
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : 'ลบรูปสินค้าไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setUploadingImages(false);
    }
  }

  async function confirmGenerate() {
    if (busy) return;
    setBusy(true);
    setActionError(null);
    // Fresh key per distinct submit attempt so re-generating after viewing a
    // previous video (even on the same revision) creates a new run, while a
    // double-click during the active request still shares the same key.
    if (!confirmKeyRef.current) {
      confirmKeyRef.current = `confirm-${plan.projectId}-${plan.revision}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
    }
    const idempotencyKey = confirmKeyRef.current;
    try {
      // ADR-04 single CTA: the backend auto-approves a draft plan, reserves
      // funds and submits the R2V run in one call.
      const references = preview.referenceImages.map((url) => ({
        type: 'product_image',
        url,
      }));
      if (preview.characterImageUrl) {
        references.push({ type: 'character_image', url: preview.characterImageUrl });
      }
      for (const vr of preview.videoReferences) {
        if (vr.url.trim()) {
          references.push({ type: 'reference_video', url: vr.url.trim() });
        }
      }
      if (preview.voiceAudioUrl) {
        references.push({ type: 'voice_audio', url: preview.voiceAudioUrl });
      }
      if (preview.secondaryVoiceAudioUrl) {
        references.push({ type: 'voice_audio', url: preview.secondaryVoiceAudioUrl });
      }
      const run = await createGenerationRun({
        projectId: plan.projectId,
        planRevision: plan.revision,
        idempotencyKey,
        aspectRatio: '9:16',
        resolution: preview.resolution,
        generateAudio: true,
        durationSeconds: preview.durationSeconds,
        references,
      });
      // Sync the shared wallet context and refresh the compiled/approved plan
      // so returning to /prompt immediately shows the Raw Prompt toggle.
      const [, latestPlan] = await Promise.all([
        refreshWallet(),
        getLatestPrompt(plan.projectId).catch(() => null),
      ]);
      if (latestPlan) {
        preview.loadPlan(
          latestPlan,
          preview.referenceImages,
          preview.characterImageUrl,
          preview.voiceAudioUrl,
          preview.voiceMode,
          preview.secondaryVoiceAudioUrl,
          preview.videoReferences,
        );
      }
      try {
        window.sessionStorage.setItem('affiliatevideo:last-run', JSON.stringify(run));
      } catch {
        // Storage unavailable — router state still carries the run.
      }
      navigate(`/projects/${encodeURIComponent(plan.projectId)}/runs/${encodeURIComponent(run.id)}`, {
        state: { run },
      });
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : 'ยืนยัน Prompt ไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      confirmKeyRef.current = null;
      setBusy(false);
    }
  }

  function setDuration(value: number) {
    preview.setGenerationSettings(
      Math.min(45, Math.max(2, value)),
      preview.resolution,
    );
  }

  async function handleVoiceAudioUpload(file: File | undefined) {
    if (voiceInputRef.current) voiceInputRef.current.value = '';
    if (!file || uploadingVoice || plan.projectId.length === 0) return;
    setUploadingVoice(true);
    setActionError(null);
    try {
      const prepared = await prepareVoiceAudioWav(file);
      const publicUrl = await uploadAudioViaPresignedUrl(prepared.blob);
      await updateProject(plan.projectId, { voiceAudioUrl: publicUrl });
      preview.setVoiceAudioUrl(publicUrl);
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : error instanceof Error
            ? error.message
            : 'อัปโหลดเสียงอ้างอิงไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setUploadingVoice(false);
    }
  }

  async function handleRemoveVoiceAudio() {
    if (uploadingVoice || plan.projectId.length === 0) return;
    setUploadingVoice(true);
    setActionError(null);
    try {
      await updateProject(plan.projectId, { voiceAudioUrl: '' });
      preview.setVoiceAudioUrl(null);
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : 'ลบเสียงอ้างอิงไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setUploadingVoice(false);
    }
  }

  async function handleSecondaryVoiceAudioUpload(file: File | undefined) {
    if (secondaryVoiceInputRef.current) secondaryVoiceInputRef.current.value = '';
    if (!file || uploadingSecondaryVoice || plan.projectId.length === 0) return;
    setUploadingSecondaryVoice(true);
    setActionError(null);
    try {
      const prepared = await prepareVoiceAudioWav(file);
      const publicUrl = await uploadAudioViaPresignedUrl(prepared.blob);
      preview.setSecondaryVoiceAudioUrl(publicUrl);
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : error instanceof Error
            ? error.message
            : 'อัปโหลดเสียงอ้างอิงคนที่ 2 ไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setUploadingSecondaryVoice(false);
    }
  }

  async function handleAddStudioVideos(files: FileList | null) {
    if (videoInputRef.current) videoInputRef.current.value = '';
    if (!files || files.length === 0 || uploadingVideos || plan.projectId.length === 0) return;
    const remaining = MAX_REFERENCE_VIDEOS - preview.videoReferences.length;
    if (remaining <= 0) {
      setActionError(`แนบวิดีโออ้างอิงได้สูงสุด ${MAX_REFERENCE_VIDEOS} คลิป`);
      return;
    }
    const chosen = Array.from(files).slice(0, remaining);
    setUploadingVideos(true);
    setActionError(null);
    try {
      const uploaded: VideoReferenceItem[] = [];
      for (const file of chosen) {
        const publicUrl = await uploadVideoViaPresignedUrl(file);
        uploaded.push({
          url: publicUrl,
          startSec: 0,
          endSec: 5,
          purpose: 'demo_action',
          note: '',
          timingHint: '',
        });
      }
      preview.setVideoReferences([...preview.videoReferences, ...uploaded]);
      setVideosDirty(true);
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : error instanceof Error
            ? error.message
            : 'อัปโหลดวิดีโออ้างอิงไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setUploadingVideos(false);
    }
  }

  function handleUpdateStudioVideo(index: number, patch: Partial<VideoReferenceItem>) {
    preview.setVideoReferences(
      preview.videoReferences.map((item, i) => (i === index ? { ...item, ...patch } : item)),
    );
    setVideosDirty(true);
  }

  function handleRemoveStudioVideo(index: number) {
    preview.setVideoReferences(preview.videoReferences.filter((_, i) => i !== index));
    setVideosDirty(true);
  }

  const secondaryAudioCode = preview.voiceAudioUrl ? '@Audio2' : '@Audio1';
  const secondaryAudioMapping = plan.referenceMappings.find(
    (m) => m.code.toLowerCase() === secondaryAudioCode.toLowerCase(),
  );

  async function handleSaveVoiceDirection() {
    const trimmed = voiceDirDraft.trim();
    if (!trimmed || savingVoiceDir) return;
    setSavingVoiceDir(true);
    setActionError(null);
    try {
      await preview.editPromptComponent('voice_direction', trimmed);
      setEditingVoiceDir(false);
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : 'บันทึกคำแนะนำน้ำเสียงไม่สำเร็จ',
      );
    } finally {
      setSavingVoiceDir(false);
    }
  }

  const audioMapping = plan.referenceMappings.find(
    (m) => m.code.toLowerCase() === '@audio1',
  );
  const voiceModeLabel =
    preview.voiceMode === 'offscreen'
      ? 'เสียงผู้บรรยาย (Off-Screen)'
      : 'เสียงตัวละคร';

  return (
    <div className="app-content studio">
      {/* Mode & Status Toolbar Card (matching Warm Editorial Studio mockup) */}
      <div className="ui-card studio-toolbar-card">
        <div className="studio-toolbar__left">
          {hasCompiledRawPrompt ? (
            <div
              className="studio-mode-toggle"
              role="tablist"
              aria-label="โหมดการแสดง Prompt"
            >
              <button
                type="button"
                role="tab"
                aria-selected={mode === 'structured'}
                className={`studio-mode-toggle__btn${mode === 'structured' ? ' active' : ''}`}
                onClick={() => setMode('structured')}
              >
                <Icon name="grid" size={14} />
                <span>โหมดอ่านง่าย (Structured)</span>
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={mode === 'raw'}
                className={`studio-mode-toggle__btn${mode === 'raw' ? ' active' : ''}`}
                onClick={() => setMode('raw')}
              >
                <Icon name="code" size={14} />
                <span>โหมดข้อความเต็ม (Raw Prompt)</span>
              </button>
            </div>
          ) : (
            <span className="studio-pill-primary">บทวิดีโอภาษาไทย</span>
          )}
          <span className="studio-rev-badge">
            Rev {plan.revision} · {plan.status === 'approved' ? 'อนุมัติแล้ว' : 'แบบร่าง'}
          </span>
        </div>

        <div className="studio-toolbar__actions">
          {hasCompiledRawPrompt && (
            <span
              className={`studio-char-counter${plan.videoPrompt.length > MAX_PROMPT_CHARS ? ' studio-char-counter--over' : ''}`}
            >
              {plan.videoPrompt.length.toLocaleString('th-TH')} / 25,000 ตัวอักษร
            </span>
          )}
          <Button
            variant="outline"
            size="sm"
            disabled={!preview.canUndo}
            onClick={preview.undo}
            aria-label="ย้อนกลับการแก้ไข"
          >
            <Icon name="undo" size={14} />
            Undo
          </Button>
          {hasCompiledRawPrompt && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                void navigator.clipboard.writeText(plan.videoPrompt);
              }}
            >
              <Icon name="copy" size={14} />
              คัดลอก
            </Button>
          )}
        </div>
      </div>

      {plan.productTitle && (
        <div className="studio-product-banner">
          <span className="studio-product-banner__label">สินค้า:</span>
          <span className="studio-product-banner__title">{plan.productTitle}</span>
        </div>
      )}

      {fallbackNoticed && (
        <Banner
          tone="info"
          icon="info"
          title="แสดงแบบข้อความเต็ม"
          description="รูปแบบ Prompt นี้ต่างจากเทมเพลตมาตรฐาน ระบบจึงแสดงข้อความเต็มเพื่อความปลอดภัย — คุณยังแก้ไขและบันทึกได้ปกติ"
          onDismiss={() => setFallbackNoticed(false)}
        />
      )}

      {actionError && (
        <Banner
          tone="danger"
          title={actionError}
          onDismiss={() => setActionError(null)}
        />
      )}

      <div className="studio-grid">
        <div className="studio-grid__main">
          {mode === 'structured' ? (
            <>
              <section
                className="ui-card studio-card"
                aria-label="Overview ฉากและตัวละคร"
              >
                <div className="studio-card__header">
                  <div className="studio-card__title-group">
                    <span className="studio-card__icon" aria-hidden="true">
                      <Icon name="info" size={16} />
                    </span>
                    <h3 className="studio-section-title">
                      ภาพรวมคลิป ฉาก และตัวละคร (Overview)
                    </h3>
                  </div>
                </div>
                <p className="studio-overview-text">
                  {(plan.overview.trim().length > 0
                    ? plan.overview
                    : parsed.overview.trim().length > 0
                      ? parsed.overview
                      : plan.concept)}
                </p>
                {(plan.visualDirection.trim().length > 0 ||
                  parsed.sceneAndSubject.trim().length > 0 ||
                  plan.character.trim().length > 0 ||
                  plan.voiceDirection.trim().length > 0) && (
                  <div className="studio-overview-grid">
                    {(plan.visualDirection.trim().length > 0 ||
                      parsed.sceneAndSubject.trim().length > 0) && (
                      <div className="studio-overview-cell">
                        <span className="studio-overview-cell__label">ฉาก &amp; แสง:</span>{' '}
                        <span>
                          {plan.visualDirection.trim().length > 0
                            ? plan.visualDirection
                            : parsed.sceneAndSubject}
                        </span>
                      </div>
                    )}
                    {plan.character.trim().length > 0 && (
                      <div className="studio-overview-cell">
                        <span className="studio-overview-cell__label">ตัวละคร:</span>{' '}
                        <span>{plan.character}</span>
                      </div>
                    )}
                    <div className="studio-overview-cell studio-overview-cell--full">
                      <div className="studio-voice-dir__head">
                        <span className="studio-overview-cell__label">
                          น้ำเสียง &amp; วิธีการพูด:
                        </span>
                        {!editingVoiceDir && (
                          <button
                            type="button"
                            className="btn-text small"
                            onClick={() => {
                              setVoiceDirDraft(plan.voiceDirection);
                              setEditingVoiceDir(true);
                            }}
                          >
                            {plan.voiceDirection ? 'แก้ไข' : '+ ระบุน้ำเสียง'}
                          </button>
                        )}
                      </div>
                      {editingVoiceDir ? (
                        <div className="studio-voice-dir__editor">
                          <textarea
                            className="text-field"
                            rows={2}
                            value={voiceDirDraft}
                            onChange={(e) => setVoiceDirDraft(e.target.value)}
                            placeholder="เช่น เสียงผู้หญิงไทยวัยรุ่นอบอุ่น เป็นกันเอง พูดจังหวะกระชับสไตล์ TikTok"
                          />
                          <div className="row" style={{ gap: 6, justifyContent: 'flex-end' }}>
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => setEditingVoiceDir(false)}
                            >
                              ยกเลิก
                            </Button>
                            <Button
                              variant="primary"
                              size="sm"
                              loading={savingVoiceDir}
                              onClick={() => void handleSaveVoiceDirection()}
                            >
                              บันทึก
                            </Button>
                          </div>
                        </div>
                      ) : (
                        <span>
                          {plan.voiceDirection.trim().length > 0
                            ? plan.voiceDirection
                            : 'ยังไม่ได้ระบุ — ระบบจะเลือกน้ำเสียงอัตโนมัติตามเนื้อหาคลิป'}
                        </span>
                      )}
                    </div>
                  </div>
                )}
              </section>

              <section
                className="ui-card studio-card"
                aria-label="การจับคู่สื่ออ้างอิง"
              >
                <div className="studio-card__header">
                  <div>
                    <h3 className="studio-section-title">
                      จับคู่สื่ออ้างอิง (Reference Mapping · Image / Video / Audio)
                    </h3>
                    <p className="studio-card__subtitle">
                      ดูได้ทันทีว่าแต่ละรหัส <code>@Image</code>, <code>@Video</code> และ <code>@Audio</code> ใช้กับสื่อไหน และให้ AI คงอะไร/ละเว้นอะไร
                    </p>
                  </div>
                </div>
                {(imagesDirty || videosDirty) && (
                  <div className="studio-ref-dirty-bar" role="status">
                    <span>
                      มีการปรับสื่ออ้างอิง — แนะนำให้ AI อัปเดต <code>@Image</code> / <code>@Video</code> และช็อตใน Prompt ให้ตรงกันก่อนสร้างวิดีโอ
                    </span>
                    <Button
                      variant="primary"
                      size="sm"
                      loading={refining}
                      onClick={() =>
                        startRefine(
                          'อัปเดต Reference Mapping (@Image / @Video / @Audio) และระบุจังหวะเรียกใช้ @Video พร้อมช่วง Timeline ในแต่ละช็อตให้สอดคล้องกับชุดสื่ออ้างอิงล่าสุดทั้งหมด',
                          { includeImages: imagesDirty },
                        )
                      }
                    >
                      ให้ AI อัปเดต Prompt ตามสื่อใหม่
                    </Button>
                  </div>
                )}
                <ReferenceMappingBar
                  referenceImages={mappingImages}
                  productImageCount={preview.referenceImages.length}
                  canAddMore={preview.referenceImages.length < MAX_PRODUCT_IMAGES}
                  uploadingImages={uploadingImages}
                  onAddImages={(files) => void handleAddReferenceImages(files)}
                  onRemoveProductImage={(index) => void handleRemoveReferenceImage(index)}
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

                <div className="studio-video-ref-section">
                  <input
                    ref={videoInputRef}
                    type="file"
                    accept="video/mp4,.mp4"
                    multiple
                    hidden
                    onChange={(e) => void handleAddStudioVideos(e.target.files)}
                  />
                  <div className="studio-voice-card__head">
                    <div className="studio-voice-card__title">
                      <Icon name="video" size={15} />
                      <span>วิดีโออ้างอิง (@Video)</span>
                      <span className="muted small tabular-nums">
                        {preview.videoReferences.length} / {MAX_REFERENCE_VIDEOS}
                      </span>
                    </div>
                    {preview.videoReferences.length < MAX_REFERENCE_VIDEOS && (
                      <Button
                        variant="outline"
                        size="sm"
                        loading={uploadingVideos}
                        onClick={() => videoInputRef.current?.click()}
                      >
                        + เพิ่มวิดีโออ้างอิง (@Video)
                      </Button>
                    )}
                  </div>
                  {preview.videoReferences.length === 0 ? (
                    <p className="muted small" style={{ margin: 0 }}>
                      ยังไม่ได้แนบวิดีโออ้างอิง — เพิ่มคลิป .mp4 เพื่ออ้างอิงท่าสาธิต, มุมกล้อง หรือจังหวะตัดต่อเฉพาะช่วง Timeline ได้
                    </p>
                  ) : (
                    <div className="video-ref-list">
                      {preview.videoReferences.map((vr, idx) => {
                        const code = `@Video${idx + 1}`;
                        const vMap = (
                          plan.referenceMappings.length > 0
                            ? plan.referenceMappings
                            : parsed.refMappings
                        ).find((m) => m.code.toLowerCase() === code.toLowerCase());
                        return (
                          <div className="video-ref-card" key={`${vr.url}-${idx}`}>
                            <div className="video-ref-card__head">
                              <span className="studio-ref-card__code">{code}</span>
                              <span className="studio-pill-muted tabular-nums">
                                {formatSecondsMMSS(vr.startSec)}–{formatSecondsMMSS(vr.endSec)}
                              </span>
                              <span className="muted small">
                                {VIDEO_PURPOSE_LABELS[vr.purpose]}
                              </span>
                              <Button
                                variant="ghost"
                                size="sm"
                                disabled={uploadingVideos}
                                onClick={() => handleRemoveStudioVideo(idx)}
                              >
                                ลบ
                              </Button>
                            </div>
                            <video
                              className="video-ref-card__player"
                              controls
                              playsInline
                              preload="metadata"
                              src={vr.url}
                              aria-label={`วิดีโออ้างอิง ${code}`}
                            />
                            <div className="video-ref-timeline-row">
                              <label className="video-ref-field">
                                <span className="video-ref-field__label">เริ่ม (MM:SS)</span>
                                <input
                                  type="text"
                                  className="text-field tabular-nums"
                                  defaultValue={formatSecondsMMSS(vr.startSec)}
                                  key={`s-${vr.url}-${vr.startSec}`}
                                  onBlur={(e) => {
                                    const sec = parseMMSS(e.target.value);
                                    if (sec !== null) handleUpdateStudioVideo(idx, { startSec: sec });
                                  }}
                                />
                              </label>
                              <label className="video-ref-field">
                                <span className="video-ref-field__label">จบ (MM:SS)</span>
                                <input
                                  type="text"
                                  className="text-field tabular-nums"
                                  defaultValue={formatSecondsMMSS(vr.endSec)}
                                  key={`e-${vr.url}-${vr.endSec}`}
                                  onBlur={(e) => {
                                    const sec = parseMMSS(e.target.value);
                                    if (sec !== null && sec > vr.startSec) {
                                      handleUpdateStudioVideo(idx, { endSec: sec });
                                    }
                                  }}
                                />
                              </label>
                              <label className="video-ref-field">
                                <span className="video-ref-field__label">จุดประสงค์</span>
                                <select
                                  className="text-field"
                                  value={vr.purpose}
                                  onChange={(e) =>
                                    handleUpdateStudioVideo(idx, {
                                      purpose: e.target.value as VideoReferencePurpose,
                                    })
                                  }
                                >
                                  {(Object.entries(VIDEO_PURPOSE_LABELS) as Array<[VideoReferencePurpose, string]>).map(
                                    ([val, label]) => (
                                      <option key={val} value={val}>
                                        {label}
                                      </option>
                                    ),
                                  )}
                                </select>
                              </label>
                            </div>
                            <input
                              type="text"
                              className="text-field"
                              value={vr.note ?? ''}
                              onChange={(e) =>
                                handleUpdateStudioVideo(idx, { note: e.target.value })
                              }
                              placeholder="รายละเอียดสิ่งที่ต้องการอ้างอิงจากช่วงนี้..."
                            />
                            {vMap && (
                              <div className="studio-voice-card__meta">
                                <div>คงไว้: {vMap.retain || '—'}</div>
                                {vMap.ignore && <div className="muted">ละเว้น: {vMap.ignore}</div>}
                              </div>
                            )}
                          </div>
                        );
                      })}
                    </div>
                  )}
                </div>

                <div className="studio-voice-card">
                  <input
                    ref={voiceInputRef}
                    type="file"
                    accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm"
                    hidden
                    onChange={(e) => void handleVoiceAudioUpload(e.target.files?.[0])}
                  />
                  <div className="studio-voice-card__head">
                    <div className="studio-voice-card__title">
                      <Icon name="mic" size={15} />
                      <span>เสียงอ้างอิง</span>
                      {preview.voiceAudioUrl && (
                        <>
                          <span className="studio-ref-card__code">@Audio1</span>
                          <span className="muted small">{voiceModeLabel}</span>
                        </>
                      )}
                    </div>
                    <div className="row" style={{ gap: 6 }}>
                      <Button
                        variant="outline"
                        size="sm"
                        loading={uploadingVoice}
                        onClick={() => voiceInputRef.current?.click()}
                      >
                        {preview.voiceAudioUrl ? 'เปลี่ยนเสียง' : '+ เพิ่มเสียงอ้างอิง (@Audio1)'}
                      </Button>
                      {preview.voiceAudioUrl && (
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={uploadingVoice}
                          onClick={() => void handleRemoveVoiceAudio()}
                        >
                          ลบเสียง
                        </Button>
                      )}
                    </div>
                  </div>
                  {preview.voiceAudioUrl ? (
                    <div className="studio-voice-card__body">
                      <audio
                        controls
                        preload="metadata"
                        src={preview.voiceAudioUrl}
                        aria-label="เสียงอ้างอิง @Audio1"
                      />
                      {audioMapping && (
                        <div className="studio-voice-card__meta">
                          <div>คงไว้: {audioMapping.retain || '—'}</div>
                          {audioMapping.ignore && (
                            <div className="muted">ละเว้น: {audioMapping.ignore}</div>
                          )}
                        </div>
                      )}
                    </div>
                  ) : (
                    <p className="muted small" style={{ margin: 0 }}>
                      ยังไม่ได้แนบไฟล์เสียงอ้างอิง — ระบบจะสร้างเสียงพูดตามคำแนะนำ “น้ำเสียง &amp; วิธีการพูด” ด้านบนอัตโนมัติ
                    </p>
                  )}

                  {preview.voiceMode !== 'offscreen' && (
                    <div style={{ marginTop: 8, paddingTop: 10, borderTop: '1px dashed var(--color-border)', display: 'flex', flexDirection: 'column', gap: 6 }}>
                      <input
                        ref={secondaryVoiceInputRef}
                        type="file"
                        accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm"
                        hidden
                        onChange={(e) => void handleSecondaryVoiceAudioUpload(e.target.files?.[0])}
                      />
                      <div className="studio-voice-card__head">
                        <div className="studio-voice-card__title" style={{ fontSize: 'var(--text-xs)' }}>
                          <Icon name="mic" size={14} />
                          <span>เสียงอ้างอิงคนที่ 2 / คนดูหลังกล้อง</span>
                          {preview.secondaryVoiceAudioUrl && (
                            <span className="studio-ref-card__code">{secondaryAudioCode}</span>
                          )}
                        </div>
                        <div className="row" style={{ gap: 6 }}>
                          <Button
                            variant="outline"
                            size="sm"
                            loading={uploadingSecondaryVoice}
                            onClick={() => secondaryVoiceInputRef.current?.click()}
                          >
                            {preview.secondaryVoiceAudioUrl ? 'เปลี่ยนเสียง' : '+ เพิ่มเสียงคนที่ 2'}
                          </Button>
                          {preview.secondaryVoiceAudioUrl && (
                            <Button
                              variant="ghost"
                              size="sm"
                              disabled={uploadingSecondaryVoice}
                              onClick={() => preview.setSecondaryVoiceAudioUrl(null)}
                            >
                              ลบเสียง
                            </Button>
                          )}
                        </div>
                      </div>
                      {preview.secondaryVoiceAudioUrl && (
                        <div className="studio-voice-card__body">
                          <audio
                            controls
                            preload="metadata"
                            src={preview.secondaryVoiceAudioUrl}
                            aria-label={`เสียงอ้างอิง ${secondaryAudioCode}`}
                          />
                          {secondaryAudioMapping && (
                            <div className="studio-voice-card__meta">
                              <div>คงไว้: {secondaryAudioMapping.retain || '—'}</div>
                              {secondaryAudioMapping.ignore && (
                                <div className="muted">ละเว้น: {secondaryAudioMapping.ignore}</div>
                              )}
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              </section>

              <section
                className="studio-timeline-section"
                aria-label="Shot-by-shot timeline"
              >
                <div className="studio-timeline-section__header">
                  <div>
                    <h3 className="studio-section-title">
                      Timeline
                    </h3>
                  </div>
                  {effectiveShots.length > 0 && (
                    <span className="studio-pill-primary tabular-nums">
                      {effectiveShots.length} Shot ·{' '}
                      {totalShotSeconds > 0 ? totalShotSeconds : preview.durationSeconds}{' '}
                      วินาที
                    </span>
                  )}
                </div>
                {effectiveShots.length > 0 ? (
                  <ShotTimeline shots={effectiveShots} onSaveShot={saveShot} />
                ) : (
                  <div className="ui-card studio-card">
                    <p className="muted small" style={{ margin: 0 }}>
                      ไม่พบช็อตในโครงสร้างมาตรฐาน — เปิดโหมดข้อความเต็มเพื่อแก้ไข
                    </p>
                  </div>
                )}
              </section>
            </>
          ) : (
            <section
              className="ui-card studio-card"
              aria-label="Raw prompt editor"
            >
              <div className="studio-card__header">
                <div>
                  <h3 className="studio-section-title">Happy Wan Raw Prompt (ฉบับเต็ม)</h3>
                  <p className="studio-card__subtitle">
                    รวมกฎเทคนิค Physics Locks &amp; Negative Prompt — sync สองทางกับโหมดอ่านง่าย
                  </p>
                </div>
              </div>
              <RawPromptEditor
                value={plan.videoPrompt}
                onSave={(nextPrompt) => void saveRawPrompt(nextPrompt)}
                saving={busy}
              />
            </section>
          )}

          <AiRefineBar
            refining={refining}
            elapsedMs={refineElapsed}
            onSubmit={startRefine}
            onCancel={cancelRefine}
            projectId={plan.projectId}
            qaReport={qaReport}
            qaError={qaError}
            qaChecking={qaChecking}
            onRunQACheck={() => void runQACheck()}
            onAutoFix={(issueMessage) => startRefine(`แก้จุดนี้ให้: ${issueMessage}`)}
            onAutoFixAll={(summaryFeedback) =>
              startRefine(`แก้ทุกจุดเหล่านี้ในรอบเดียว โดยไม่แก้ส่วนอื่นที่ไม่เกี่ยวข้อง:\n${summaryFeedback}`)
            }
          />
        </div>

        <div className="studio-grid__side">
          <CostAndConfirmPanel
            estimateSatang={estimateSatang}
            estimateReady={estimateReady}
            durationSeconds={preview.durationSeconds}
            resolution={preview.resolution}
            onDurationChange={setDuration}
            onResolutionChange={(resolution) =>
              preview.setGenerationSettings(preview.durationSeconds, resolution)
            }
            onConfirm={() => void confirmGenerate()}
            confirming={busy}
            promptReady={plan.videoPrompt.trim().length > 0}
            blockedByLint={hasBlockingLintError(lintResult)}
          />
        </div>
      </div>
    </div>
  );
}