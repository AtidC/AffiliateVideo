import { useCallback, useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { useTopbarOverride } from '../../shared/AppShell';
import { Badge, Banner, Button, Icon } from '../../shared/ui';
import { getProject, type ProjectSummary } from '../projects/projectsRepository';
import { usePromptStudio } from '../prompt_studio/PromptStudioContext';
import { getLatestPrompt } from '../prompt_studio/promptRepository';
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
  computeSubmittingProgress,
  formatElapsedMMSS,
  getSucceededSceneOutputs,
  isNsfwFailure,
  isRunTerminal,
} from './generationHelpers';

const POLL_INTERVAL_MS = 8000;
const LAST_RUN_STORAGE_KEY = 'affiliatevideo:last-run';

export interface PendingGeneratePayload {
  projectId: string;
  planRevision: number;
  idempotencyKey: string;
  aspectRatio: string;
  resolution: '480p' | '720p';
  generateAudio: boolean;
  durationSeconds: number;
  references: Array<{ type: string; url: string }>;
  productTitle?: string;
  productThumb?: string;
}

function readPendingGenerate(state: unknown): PendingGeneratePayload | null {
  if (!state || typeof state !== 'object' || !('pendingGenerate' in state)) {
    return null;
  }
  const candidate = (state as { pendingGenerate?: unknown }).pendingGenerate;
  if (!candidate || typeof candidate !== 'object') return null;
  const p = candidate as Partial<PendingGeneratePayload>;
  if (
    typeof p.projectId !== 'string' ||
    !p.projectId ||
    typeof p.idempotencyKey !== 'string' ||
    !p.idempotencyKey ||
    !Array.isArray(p.references)
  ) {
    return null;
  }
  return p as PendingGeneratePayload;
}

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
  const [pendingGenerate, setPendingGenerate] = useState<PendingGeneratePayload | null>(() =>
    readPendingGenerate(location.state),
  );
  const submittedKeyRef = useRef<string | null>(null);
  const mountedAtRef = useRef<number>(Date.now());
  const wasActiveRef = useRef(false);
  const redirectedRef = useRef(false);

  // When the URL carries a runId, this screen is read/poll only: the run was
  // already created. When on /generate without runId, it submits immediately.
  const urlRunId = runId ?? null;

  useEffect(() => {
    const incoming = readPendingGenerate(location.state);
    if (incoming) setPendingGenerate(incoming);
  }, [location.state]);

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

    const fallbackPromptPath = projectId
      ? `/projects/${encodeURIComponent(projectId)}/prompt`
      : '/create';

    if (!pendingGenerate) {
      if (!projectId) {
        navigate('/create', { replace: true });
        return;
      }
      setBusy(true);
      try {
        const loaded = await getProject(projectId, signal);
        if (loaded.latestRunId) {
          navigate(
            `/projects/${encodeURIComponent(projectId)}/runs/${encodeURIComponent(loaded.latestRunId)}`,
            { replace: true },
          );
        } else {
          navigate(fallbackPromptPath, { replace: true });
        }
      } catch (e) {
        if (e instanceof DOMException && e.name === 'AbortError') return;
        navigate(fallbackPromptPath, { replace: true });
      } finally {
        setBusy(false);
      }
      return;
    }

    if (submittedKeyRef.current === pendingGenerate.idempotencyKey) {
      return;
    }
    submittedKeyRef.current = pendingGenerate.idempotencyKey;
    setBusy(true);
    setError(null);
    try {
      const createdRun = await createGenerationRun({
        projectId: pendingGenerate.projectId,
        planRevision: pendingGenerate.planRevision,
        idempotencyKey: pendingGenerate.idempotencyKey,
        aspectRatio: pendingGenerate.aspectRatio,
        resolution: pendingGenerate.resolution,
        generateAudio: pendingGenerate.generateAudio,
        durationSeconds: pendingGenerate.durationSeconds,
        references: pendingGenerate.references,
      });
      void refreshWallet();
      void getLatestPrompt(pendingGenerate.projectId).catch(() => null);
      try {
        window.sessionStorage.setItem(LAST_RUN_STORAGE_KEY, JSON.stringify(createdRun));
      } catch {
        // ignore storage failures
      }
      wasActiveRef.current = true;
      setRun(createdRun);
      navigate(
        `/projects/${encodeURIComponent(pendingGenerate.projectId)}/runs/${encodeURIComponent(createdRun.id)}`,
        { replace: true, state: { run: createdRun } },
      );
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') return;
      setError(e instanceof ApiException ? e.message : 'เกิดข้อผิดพลาด กรุณาลองอีกครั้ง');
    } finally {
      setBusy(false);
    }
  }, [urlRunId, pendingGenerate, projectId, navigate, refreshWallet]);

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
    void start(controller.signal);
    return () => controller.abort();
  }, [start, urlRunId, location.state]);

  const runIdToPoll = run?.id ?? null;
  const runIsTerminal = run ? isRunTerminal(run.status) : true;
  const hasReadyVideo = run ? getSucceededSceneOutputs(run).length > 0 : false;
  const isVideoReady = run !== null && (run.status === 'succeeded' || hasReadyVideo);
  const isSubmitting = !run && pendingGenerate !== null && !error;

  // Track whether the user actively watched this run progress.
  useEffect(() => {
    if (run && !runIsTerminal) {
      wasActiveRef.current = true;
    }
  }, [run, runIsTerminal]);

  // Live 1-second elapsed timer while submitting or running.
  useEffect(() => {
    if (isSubmitting) {
      setElapsedSec(computeElapsedSec(undefined, mountedAtRef.current));
      const timer = window.setInterval(() => {
        setElapsedSec(computeElapsedSec(undefined, mountedAtRef.current));
      }, 1000);
      return () => window.clearInterval(timer);
    }
    if (!run) return;
    setElapsedSec(computeElapsedSec(run.createdAt, mountedAtRef.current));
    if (runIsTerminal) return;
    const timer = window.setInterval(() => {
      setElapsedSec(computeElapsedSec(run.createdAt, mountedAtRef.current));
    }, 1000);
    return () => window.clearInterval(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isSubmitting, run?.createdAt, runIsTerminal, runIdToPoll]);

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
    navigate(resultPath, { replace: true, state: { run } });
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
    : (pendingGenerate?.durationSeconds ?? 0);
  const displayResolution = run?.resolution || pendingGenerate?.resolution || preview.resolution;
  const progress = run
    ? computeGenerationProgress(run, elapsedSec)
    : isSubmitting
      ? computeSubmittingProgress(elapsedSec)
      : null;

  const productTitle =
    project?.productTitle?.trim() ||
    pendingGenerate?.productTitle?.trim() ||
    preview.plan.productTitle?.trim() ||
    'วิดีโอของคุณ';
  const productThumb =
    project?.thumbnailUrl ||
    project?.referenceImages?.[0] ||
    pendingGenerate?.productThumb ||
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
        {busy && !run && !isSubmitting && (
          <div className="ui-card gen-card gen-card--loading">
            <span className="spinner large" />
          </div>
        )}

        {error && (
          <div className="gen-error-wrap">
            <Banner tone="danger" title="เกิดข้อผิดพลาด" description={error} />
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <Button variant="outline" onClick={() => navigate(promptPath)}>
                กลับไปหน้า Prompt
              </Button>
              <Button
                variant="primary"
                disabled={busy}
                onClick={() => {
                  if (!urlRunId && pendingGenerate) {
                    submittedKeyRef.current = null;
                  }
                  void start();
                }}
              >
                ลองอีกครั้ง
              </Button>
            </div>
          </div>
        )}

        {isSubmitting && progress && (
          <div className="gen-ring-wrap">
            <div className="gen-ring-preview">
              {productThumb && (
                <img
                  className="gen-ring-preview__bg"
                  src={productThumb}
                  alt=""
                  aria-hidden="true"
                />
              )}
              <div className="gen-ring-preview__content">
                <div
                  className="gen-ring-box"
                  role="progressbar"
                  aria-valuenow={progress.percent}
                  aria-valuemin={0}
                  aria-valuemax={100}
                  aria-label={progress.stageLabel}
                >
                  <svg width="112" height="112" viewBox="0 0 100 100" aria-hidden="true">
                    <circle
                      cx="50"
                      cy="50"
                      r="42"
                      fill="none"
                      stroke="rgba(255,255,255,0.14)"
                      strokeWidth="7"
                    />
                    <circle
                      cx="50"
                      cy="50"
                      r="42"
                      fill="none"
                      stroke="var(--color-primary)"
                      strokeWidth="7"
                      strokeLinecap="round"
                      strokeDasharray="264"
                      strokeDashoffset={String(264 - (264 * Math.min(100, Math.max(0, progress.percent))) / 100)}
                      transform="rotate(-90 50 50)"
                      style={{ transition: 'stroke-dashoffset 0.4s ease' }}
                    />
                  </svg>
                  <span className="gen-ring-pct tabular-nums">{progress.percent}%</span>
                </div>
                <div className="gen-ring-stage">{progress.stageLabel}</div>
                <div className="gen-ring-meta tabular-nums">
                  {formatElapsedMMSS(elapsedSec)} · 9:16 {displayResolution}
                  {totalDurationSec > 0 ? ` · ${totalDurationSec} วิ` : ''}
                </div>
              </div>
            </div>
            <div className="gen-ring-title">{productTitle}</div>
            <p className="gen-ring-hint">
              ปกติใช้เวลา 2–5 นาที · บันทึกไว้ในคลังวิดีโอให้อัตโนมัติ
            </p>
            <div className="gen-ring-actions">
              <Button variant="outline" onClick={() => navigate('/videos')}>
                ดูวิดีโออื่นในคลังระหว่างรอ
              </Button>
              <Button variant="ghost" onClick={() => navigate('/create')}>
                <Icon name="plusCircle" size={16} />
                สร้างวิดีโออื่นรอ
              </Button>
            </div>
          </div>
        )}

        {run && progress && (
          progress.isActive ? (
            <div className="gen-ring-wrap">
              <div className="gen-ring-preview">
                {productThumb && (
                  <img
                    className="gen-ring-preview__bg"
                    src={productThumb}
                    alt=""
                    aria-hidden="true"
                  />
                )}
                <div className="gen-ring-preview__content">
                  <div
                    className="gen-ring-box"
                    role="progressbar"
                    aria-valuenow={progress.percent}
                    aria-valuemin={0}
                    aria-valuemax={100}
                    aria-label={progress.stageLabel}
                  >
                    <svg width="112" height="112" viewBox="0 0 100 100" aria-hidden="true">
                      <circle
                        cx="50"
                        cy="50"
                        r="42"
                        fill="none"
                        stroke="rgba(255,255,255,0.14)"
                        strokeWidth="7"
                      />
                      <circle
                        cx="50"
                        cy="50"
                        r="42"
                        fill="none"
                        stroke="var(--color-primary)"
                        strokeWidth="7"
                        strokeLinecap="round"
                        strokeDasharray="264"
                        strokeDashoffset={String(264 - (264 * Math.min(100, Math.max(0, progress.percent))) / 100)}
                        transform="rotate(-90 50 50)"
                        style={{ transition: 'stroke-dashoffset 0.4s ease' }}
                      />
                    </svg>
                    <span className="gen-ring-pct tabular-nums">{progress.percent}%</span>
                  </div>
                  <div className="gen-ring-stage">{progress.stageLabel}</div>
                  <div className="gen-ring-meta tabular-nums">
                    {formatElapsedMMSS(elapsedSec)} · 9:16 {preview.resolution}
                    {totalDurationSec > 0 ? ` · ${totalDurationSec} วิ` : ''}
                  </div>
                  {isMultiSceneLegacy && (
                    <div className="gen-ring-meta">
                      {succeeded} จาก {total} ส่วน
                    </div>
                  )}
                </div>
              </div>
              <div className="gen-ring-title">{productTitle}</div>
              <p className="gen-ring-hint">
                ปกติใช้เวลา 2–5 นาที · บันทึกไว้ในคลังวิดีโอให้อัตโนมัติ
              </p>
              <div className="gen-ring-actions">
                <Button variant="outline" onClick={() => navigate('/videos')}>
                  ดูวิดีโออื่นในคลังระหว่างรอ
                </Button>
                <Button variant="ghost" onClick={() => navigate('/create')}>
                  <Icon name="plusCircle" size={16} />
                  สร้างวิดีโออื่นรอ
                </Button>
              </div>
            </div>
          ) : (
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
                    className="progress-fill"
                    style={{ width: `${progress.percent}%` }}
                  />
                </div>
                <div className="row between small">
                  <span>{progress.stageLabel}</span>
                  <strong className="tabular-nums">{progress.percent}%</strong>
                </div>
                {isMultiSceneLegacy && (
                  <p className="muted small" style={{ margin: 0 }}>
                    {succeeded} จาก {total} ส่วน (Legacy Multi-Scene Run)
                  </p>
                )}
              </div>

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

              {isFailed && (
                <div className="gen-card__actions">
                  {nsfwBlocked ? (
                    <>
                      <Button variant="outline" onClick={() => navigate('/videos')}>
                        ไปหน้าวิดีโอของฉัน
                      </Button>
                      <Button variant="primary" onClick={() => navigate(promptPath, { state: { from: '/videos' } })}>
                        กลับไปแก้ Prompt / รูปอ้างอิง
                      </Button>
                    </>
                  ) : (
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
          )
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
