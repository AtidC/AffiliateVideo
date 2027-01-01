import { useCallback, useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { useTopbarOverride } from '../../shared/AppShell';
import { Badge, Banner, Button, Icon } from '../../shared/ui';
import { getProject, type ProjectSummary } from '../projects/projectsRepository';
import { usePromptStudio } from '../prompt_studio/PromptStudioContext';
import { VIDEO_FORMAT } from '../prompt_studio/promptRepository';
import { useWallet } from '../wallet/WalletContext';
import {
  createGenerationRun,
  getRun,
  syncRun,
  retryScene,
  type GenerationRunView,
} from './generationRepository';
import {
  computeGenerationProgress,
  formatElapsedMMSS,
  getSucceededSceneOutputs,
  isNsfwFailure,
  isRunTerminal,
} from './generationHelpers';

const POLL_INTERVAL_MS = 8000;
const COMPLETE_REDIRECT_DELAY_MS = 800;
const LAST_RUN_STORAGE_KEY = 'affiliatevideo:last-run';

function computeElapsedSec(createdAt: string | undefined, fallbackMs: number): number {
  const parsed = createdAt ? Date.parse(createdAt) : Number.NaN;
  const startMs = Number.isFinite(parsed) ? parsed : fallbackMs;
  return Math.max(0, Math.floor((Date.now() - startMs) / 1000));
}

function statusLabel(status: string, hasReadyVideo = false, nsfwBlocked = false): string {
  switch (status) {
    case 'succeeded':
      return 'เสร็จแล้ว';
    case 'processing':
      return 'กำลังสร้าง';
    case 'failed':
      return nsfwBlocked ? 'ไม่ผ่านเกณฑ์ความปลอดภัย' : 'ล้มเหลว';
    case 'submitted':
      return 'ส่งงานแล้ว';
    case 'reconciliation_required':
      return hasReadyVideo ? 'เสร็จแล้ว' : 'รอตรวจสอบ';
    case 'cancelled':
      return 'ยกเลิกแล้ว';
    default:
      return 'รอคิว';
  }
}

function statusTone(
  status: string,
  hasReadyVideo = false,
): 'success' | 'warning' | 'danger' | 'neutral' | 'primary' {
  if (status === 'succeeded') return 'success';
  if (status === 'reconciliation_required') return hasReadyVideo ? 'success' : 'danger';
  if (status === 'failed' || status === 'cancelled') return 'danger';
  if (status === 'processing') return 'primary';
  return 'neutral';
}

function readStateRun(state: unknown): GenerationRunView | null {
  if (
    state &&
    typeof state === 'object' &&
    'run' in state &&
    typeof (state as { run?: unknown }).run === 'object' &&
    (state as { run: unknown }).run !== null
  ) {
    return (state as { run: GenerationRunView }).run;
  }
  return null;
}

export function GenerationProgressScreen() {
  const navigate = useNavigate();
  const location = useLocation();
  const { projectId, runId } = useParams();
  const preview = usePromptStudio();
  const { refresh: refreshWallet } = useWallet();
  const [project, setProject] = useState<ProjectSummary | null>(null);
  const [run, setRun] = useState<GenerationRunView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [retrySceneId, setRetrySceneId] = useState<string | null>(null);
  const [elapsedSec, setElapsedSec] = useState(0);
  const startedRef = useRef(false);
  const mountedAtRef = useRef<number>(Date.now());
  const wasActiveRef = useRef(false);
  const redirectedRef = useRef(false);

  // When the URL carries a runId, this screen is read/poll only: the run was
  // already created by the single-CTA confirm in PromptStudioScreen.
  const urlRunId = runId ?? null;

  // Non-blocking project fetch so thumbnail & title survive page refreshes.
  useEffect(() => {
    if (!projectId) return;
    const controller = new AbortController();
    void getProject(projectId, controller.signal)
      .then((loaded) => setProject(loaded))
      .catch(() => {
        // Fallback to PromptStudioContext values when project fetch fails.
      });
    return () => controller.abort();
  }, [projectId]);

  const start = useCallback(async (signal?: AbortSignal) => {
    // URL-first: never double-submit createGenerationRun when the run already
    // exists (ADR-04). Read or poll the existing run instead. The confirm
    // response carries no scenes, so getRun must always run to fetch them.
    if (urlRunId) {
      setBusy(true);
      setError(null);
      try {
        setRun(await getRun(urlRunId, signal));
      } catch (e) {
        if (e instanceof DOMException && e.name === 'AbortError') return;
        setError(e instanceof ApiException ? e.message : 'โหลดสถานะการสร้างไม่สำเร็จ');
      } finally {
        setBusy(false);
      }
      return;
    }
    const plan = preview.plan;
    if (plan.projectId.length === 0) {
      setError('ไม่พบโปรเจกต์ กรุณาสร้าง Video Prompt ใหม่');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      // Product reference images (1-49) + optional character sheet image
      // (1) — never more than 50 image_urls per the Happy Wan API spec.
      const references = preview.referenceImages.map((url) => ({
        type: 'product_image',
        url,
      }));
      if (preview.characterImageUrl) {
        references.push({ type: 'character_image', url: preview.characterImageUrl });
      }
      let result = await createGenerationRun({
        projectId: plan.projectId,
        planRevision: plan.revision,
        idempotencyKey: `confirm-${plan.projectId}-${plan.revision}`,
        aspectRatio: VIDEO_FORMAT,
        resolution: preview.resolution,
        generateAudio: true,
        durationSeconds: preview.durationSeconds,
        references,
      });
      if (result.status === 'submitted' || result.status === 'processing') {
        result = await syncRun(result.id);
      }
      setRun(result);
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'เกิดข้อผิดพลาด กรุณาลองอีกครั้ง');
    } finally {
      setBusy(false);
    }
  }, [
    urlRunId,
    preview.plan,
    preview.durationSeconds,
    preview.referenceImages,
    preview.characterImageUrl,
    preview.resolution,
  ]);

  useEffect(() => {
    const controller = new AbortController();
    const stateRun = readStateRun(location.state);
    if (urlRunId) {
      // The confirm response carries no scenes: use it as an optimistic
      // starting point, but always fetch the real run (with scenes).
      if (stateRun && stateRun.id === urlRunId) {
        setRun(stateRun);
      }
      void start(controller.signal);
      return () => controller.abort();
    }
    if (startedRef.current) return;
    startedRef.current = true;
    void start();
    return () => controller.abort();
  }, [start, urlRunId, location.state]);

  const runIdToPoll = run?.id ?? null;
  const runIsTerminal = run ? isRunTerminal(run.status) : true;
  const hasReadyVideo = run ? getSucceededSceneOutputs(run).length > 0 : false;
  const isVideoReady = run !== null && (run.status === 'succeeded' || hasReadyVideo);

  // Track whether the user actively watched this run progress so already-done
  // runs redirect immediately while just-finished runs briefly show 100%.
  useEffect(() => {
    if (run && !runIsTerminal) {
      wasActiveRef.current = true;
    }
  }, [run, runIsTerminal]);

  // Live 1-second elapsed timer derived from run.createdAt (or mount time).
  useEffect(() => {
    if (!run) return;
    setElapsedSec(computeElapsedSec(run.createdAt, mountedAtRef.current));
    if (runIsTerminal) return;
    const timer = window.setInterval(() => {
      setElapsedSec(computeElapsedSec(run.createdAt, mountedAtRef.current));
    }, 1000);
    return () => window.clearInterval(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [run?.createdAt, runIsTerminal, runIdToPoll]);

  // Sequential auto-poll every 8s using recursive setTimeout so requests
  // never overlap and responses never tear down/restart the timer.
  useEffect(() => {
    if (!runIdToPoll || runIsTerminal) return;
    let cancelled = false;
    let timerId: number | null = null;

    const scheduleNext = () => {
      if (cancelled) return;
      timerId = window.setTimeout(() => {
        void syncRun(runIdToPoll)
          .then((updated) => {
            if (cancelled) return;
            setRun(updated);
            if (isRunTerminal(updated.status)) {
              void refreshWallet();
              return;
            }
            scheduleNext();
          })
          .catch(() => {
            // Transient poll failures keep the loop running; the next tick
            // retries. Terminal reconciliation happens on success.
            scheduleNext();
          });
      }, POLL_INTERVAL_MS);
    };

    scheduleNext();
    return () => {
      cancelled = true;
      if (timerId !== null) window.clearTimeout(timerId);
    };
  }, [runIdToPoll, runIsTerminal, refreshWallet]);

  // Auto-redirect straight to /result once the video is ready, replacing the
  // waiting-screen history entry so browser Back skips it cleanly.
  useEffect(() => {
    if (!run || !isVideoReady || redirectedRef.current) return;
    redirectedRef.current = true;
    try {
      window.sessionStorage.setItem(LAST_RUN_STORAGE_KEY, JSON.stringify(run));
    } catch {
      // Storage full/unavailable — router state still carries the run.
    }
    const resultPath = projectId
      ? `/projects/${encodeURIComponent(projectId)}/result`
      : '/videos';
    const goToResult = () => {
      navigate(resultPath, { replace: true, state: { run } });
    };
    if (!wasActiveRef.current) {
      goToResult();
      return;
    }
    const timerId = window.setTimeout(goToResult, COMPLETE_REDIRECT_DELAY_MS);
    return () => window.clearTimeout(timerId);
  }, [run, isVideoReady, projectId, navigate]);

  function requestRetry(sceneId: string) {
    setRetrySceneId(sceneId);
  }

  async function confirmRetry() {
    if (!run || !retrySceneId) return;
    setBusy(true);
    setError(null);
    try {
      const updated = await retryScene(run.id, retrySceneId);
      wasActiveRef.current = true;
      redirectedRef.current = false;
      setRun(updated);
      setRetrySceneId(null);
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'เกิดข้อผิดพลาด กรุณาลองอีกครั้ง');
      setRetrySceneId(null);
    } finally {
      setBusy(false);
    }
  }

  const succeeded = run?.scenes.filter((s) => s.status === 'succeeded').length ?? 0;
  const total = run?.scenes.length ?? 0;
  const isMultiSceneLegacy = total > 1;
  const primaryScene = run?.scenes[0] ?? null;
  const primaryError = primaryScene?.errorMessage;
  const isFailed =
    run !== null &&
    !isVideoReady &&
    (run.status === 'failed' || run.status === 'cancelled');
  const nsfwBlocked = isFailed && isNsfwFailure(primaryError);
  const totalDurationSec = run
    ? run.scenes.reduce((sum, s) => sum + (s.durationSeconds ?? 0), 0)
    : 0;
  const progress = run ? computeGenerationProgress(run, elapsedSec) : null;

  const productTitle =
    project?.productTitle?.trim() || preview.plan.productTitle?.trim() || 'วิดีโอของคุณ';
  const productThumb =
    project?.thumbnailUrl ||
    project?.referenceImages?.[0] ||
    preview.referenceImages[0] ||
    null;
  const promptPath = projectId
    ? `/projects/${encodeURIComponent(projectId)}/prompt`
    : '/create';

  const topbarOverride = isVideoReady
    ? {
        title: 'สร้างวิดีโอเสร็จแล้ว',
        subtitle: 'วิดีโอของคุณพร้อมเปิดดูและดาวน์โหลดแล้ว',
      }
    : nsfwBlocked
      ? {
          title: 'เนื้อหาไม่ผ่านเกณฑ์ความปลอดภัย',
          subtitle: 'กรุณาปรับ Prompt หรือเปลี่ยนรูปอ้างอิงแล้วลองใหม่',
        }
      : isFailed
        ? {
            title: 'สร้างวิดีโอไม่สำเร็จ',
            subtitle: 'ระบบคืนยอดจองเข้ากระเป๋าเงินให้คุณเต็มจำนวนแล้ว',
          }
        : null;
  useTopbarOverride(topbarOverride);

  return (
    <>
      <div className="app-content gen-progress-page">
        {busy && !run && (
          <div className="ui-card gen-card gen-card--loading">
            <span className="spinner large" />
          </div>
        )}

        {error && (
          <div className="gen-error-wrap">
            <Banner tone="danger" title="เกิดข้อผิดพลาด" description={error} />
            <Button variant="outline" disabled={busy} onClick={() => void start()}>
              ลองอีกครั้ง
            </Button>
          </div>
        )}

        {run && progress && (
          <div className="ui-card gen-card">
            <div className="gen-card__meta">
              <div className="gen-card__product">
                {productThumb && (
                  <img
                    className="gen-card__thumb"
                    src={productThumb}
                    alt={productTitle}
                  />
                )}
                <div className="gen-card__product-info">
                  <div className="gen-card__product-title">{productTitle}</div>
                  <div className="muted small tabular-nums">
                    9:16 · {preview.resolution}
                    {totalDurationSec > 0 ? ` · ${totalDurationSec} วินาที` : ''}
                  </div>
                </div>
              </div>
              <div className="gen-card__status">
                {progress.isActive && (
                  <span className="muted small tabular-nums">
                    ผ่านไปแล้ว {formatElapsedMMSS(elapsedSec)}
                  </span>
                )}
                <Badge tone={statusTone(run.status, hasReadyVideo)}>
                  {statusLabel(run.status, hasReadyVideo, nsfwBlocked)}
                </Badge>
              </div>
            </div>

            <div className="gen-card__progress">
              <div
                className="progress-track"
                role="progressbar"
                aria-valuenow={progress.percent}
                aria-valuemin={0}
                aria-valuemax={100}
              >
                <div
                  className={`progress-fill${progress.isActive ? ' progress-fill--active' : ''}`}
                  style={{ width: `${progress.percent}%` }}
                />
              </div>
              <div className="row between small">
                <span>{progress.stageLabel}</span>
                <strong className="tabular-nums">{progress.percent}%</strong>
              </div>
              {progress.isActive && (
                <p className="muted small" style={{ margin: 0 }}>
                  ปกติใช้เวลาประมาณ 2–5 นาที ขึ้นอยู่กับความยาววิดีโอ
                </p>
              )}
              {isMultiSceneLegacy && (
                <p className="muted small" style={{ margin: 0 }}>
                  {succeeded} จาก {total} ส่วน (Legacy Multi-Scene Run)
                </p>
              )}
            </div>

            {progress.isActive && (
              <div className="gen-card__reassure">
                คุณสามารถสลับไปสร้างคลิปอื่นรอได้ ระบบจะบันทึกวิดีโอไว้ในหน้า “โปรเจกต์” ให้อัตโนมัติ
              </div>
            )}

            {isFailed && nsfwBlocked && (
              <Banner
                tone="danger"
                title="เนื้อหาไม่ผ่านเกณฑ์ความปลอดภัย (NSFW)"
                description="ผู้ให้บริการสร้างวิดีโอปฏิเสธคำขอนี้ ระบบคืนยอดจองเข้ากระเป๋าเงินให้คุณเต็มจำนวนแล้ว แนะนำให้แก้ไข Prompt หรือเปลี่ยนรูปอ้างอิงก่อนลองสร้างใหม่"
              />
            )}

            {isFailed && !nsfwBlocked && (
              <Banner
                tone="danger"
                title="สร้างวิดีโอไม่สำเร็จ"
                description={
                  primaryError
                    ? `${primaryError} · ระบบคืนยอดจองเข้ากระเป๋าเงินให้คุณเต็มจำนวนแล้ว`
                    : 'เกิดข้อผิดพลาดระหว่างสร้างวิดีโอ · ระบบคืนยอดจองเข้ากระเป๋าเงินให้คุณเต็มจำนวนแล้ว'
                }
              />
            )}

            {(progress.isActive || isFailed) && (
              <div className="gen-card__actions">
                {progress.isActive && (
                  <>
                    <Button variant="outline" onClick={() => navigate('/create')}>
                      <Icon name="plusCircle" size={16} />
                      สร้างวิดีโออื่นรอ
                    </Button>
                    <Button variant="outline" onClick={() => navigate('/videos')}>
                      ไปหน้าวิดีโอของฉัน
                    </Button>
                  </>
                )}

                {isFailed && nsfwBlocked && (
                  <>
                    <Button variant="outline" onClick={() => navigate('/videos')}>
                      ไปหน้าวิดีโอของฉัน
                    </Button>
                    <Button variant="primary" onClick={() => navigate(promptPath, { state: { from: '/videos' } })}>
                      กลับไปแก้ Prompt / รูปอ้างอิง
                    </Button>
                  </>
                )}

                {isFailed && !nsfwBlocked && (
                  <>
                    <Button variant="outline" onClick={() => navigate('/videos')}>
                      ไปหน้าวิดีโอของฉัน
                    </Button>
                    <Button variant="outline" onClick={() => navigate(promptPath, { state: { from: '/videos' } })}>
                      กลับไปแก้ Prompt
                    </Button>
                    {!isMultiSceneLegacy && primaryScene?.status === 'failed' && (
                      <Button
                        variant="primary"
                        disabled={busy}
                        onClick={() => requestRetry(primaryScene.sceneId)}
                      >
                        ลองสร้างวิดีโอใหม่
                      </Button>
                    )}
                  </>
                )}
              </div>
            )}
          </div>
        )}

        {run && isMultiSceneLegacy && (
          <div className="scene-grid">
            {run.scenes.map((scene) => (
              <div className="card tight" key={scene.sceneId}>
                <div className="row between">
                  <div style={{ flex: 1 }}>
                    <div style={{ fontWeight: 600 }}>{scene.sceneId}</div>
                    {scene.errorMessage && (
                      <div className="danger small">{scene.errorMessage}</div>
                    )}
                  </div>
                  {scene.status === 'failed' ? (
                    <button
                      type="button"
                      className="btn-text"
                      disabled={busy}
                      onClick={() => requestRetry(scene.sceneId)}
                    >
                      ลองใหม่
                    </button>
                  ) : (
                    <span className="muted small">{statusLabel(scene.status)}</span>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {retrySceneId && (
        <div
          className="cropper-overlay"
          role="dialog"
          aria-modal="true"
          aria-label="ยืนยันการลองใหม่"
          onClick={(e) => {
            if (e.target === e.currentTarget) setRetrySceneId(null);
          }}
        >
          <div className="cropper-card">
            <strong>
              {isMultiSceneLegacy ? 'ยืนยันการลองใหม่' : 'ยืนยันการสร้างวิดีโอใหม่'}
            </strong>
            <p className="small" style={{ lineHeight: 1.6, marginTop: 8 }}>
              {isMultiSceneLegacy
                ? 'การลองใหม่เฉพาะ Scene นี้อาจมีค่าใช้จ่ายเพิ่มเติม — Scene ที่สำเร็จแล้วจะไม่ถูกสร้างซ้ำ'
                : 'การลองสร้างวิดีโอใหม่อาจมีค่าใช้จ่ายเพิ่มเติมตามความยาววิดีโอที่เลือก'}
            </p>
            <div className="row" style={{ marginTop: 16, justifyContent: 'flex-end' }}>
              <Button variant="ghost" onClick={() => setRetrySceneId(null)}>
                ยกเลิก
              </Button>
              <Button variant="primary" loading={busy} onClick={() => void confirmRetry()}>
                {isMultiSceneLegacy ? 'ยืนยันลองใหม่' : 'ยืนยันสร้างใหม่'}
              </Button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
