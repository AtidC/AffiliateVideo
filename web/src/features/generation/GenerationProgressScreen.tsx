import { useCallback, useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import { Badge } from '../../shared/ui';
import { Button } from '../../shared/ui';
import { useCreativePreview } from '../creative_preview/CreativePreviewContext';
import { VIDEO_FORMAT } from '../creative_preview/creativeRepository';
import {
  confirmAndGenerate,
  getRun,
  pollRun,
  retryScene,
  type GenerationRunView,
} from './generationRepository';
import { isRunTerminal } from './generationHelpers';

const POLL_INTERVAL_MS = 4000;
const LAST_RUN_STORAGE_KEY = 'affiliatevideo:last-run';

function statusLabel(status: string): string {
  switch (status) {
    case 'succeeded':
      return 'เสร็จแล้ว';
    case 'processing':
      return 'กำลังสร้าง';
    case 'failed':
      return 'ล้มเหลว';
    case 'submitted':
      return 'ส่งงานแล้ว';
    default:
      return 'รอคิว';
  }
}

function statusTone(status: string): 'success' | 'warning' | 'danger' | 'neutral' | 'primary' {
  if (status === 'succeeded') return 'success';
  if (status === 'failed') return 'danger';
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
  const preview = useCreativePreview();
  const [run, setRun] = useState<GenerationRunView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [retrySceneId, setRetrySceneId] = useState<string | null>(null);
  const startedRef = useRef(false);

  // When the URL carries a runId, this screen is read/poll only: the run was
  // already created by the single-CTA confirm in CreativePreviewScreen.
  const urlRunId = runId ?? null;

  const start = useCallback(async (signal?: AbortSignal) => {
    // URL-first: never double-submit confirmAndGenerate when the run already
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
      setError('ไม่พบโปรเจกต์ กรุณาสร้าง Creative Preview ใหม่');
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
      let result = await confirmAndGenerate({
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
        result = await pollRun(result.id);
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

  // Auto-poll every 4s while the run is not terminal; stops on terminal
  // state or unmount.
  useEffect(() => {
    if (!run || isRunTerminal(run.status)) return;
    const timer = window.setInterval(() => {
      void pollRun(run.id)
        .then((updated) => setRun(updated))
        .catch(() => {
          // Transient poll failures keep the loop running; the next tick
          // retries. Terminal reconciliation happens on success.
        });
    }, POLL_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [run]);

  function requestRetry(sceneId: string) {
    setRetrySceneId(sceneId);
  }

  async function confirmRetry() {
    if (!run || !retrySceneId) return;
    setBusy(true);
    setError(null);
    try {
      const updated = await retryScene(run.id, retrySceneId);
      setRun(updated);
      setRetrySceneId(null);
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'เกิดข้อผิดพลาด กรุณาลองอีกครั้ง');
      setRetrySceneId(null);
    } finally {
      setBusy(false);
    }
  }

  function openResult() {
    if (!run) return;
    try {
      window.sessionStorage.setItem(LAST_RUN_STORAGE_KEY, JSON.stringify(run));
    } catch {
      // Storage full/unavailable — router state still carries the run.
    }
    navigate(
      projectId ? `/projects/${encodeURIComponent(projectId)}/result` : '/result',
      { state: { run } },
    );
  }

  const succeeded = run?.scenes.filter((s) => s.status === 'succeeded').length ?? 0;
  const total = run?.scenes.length ?? 0;

  return (
    <>
      <div className="app-bar">
        <h1>กำลัง Generate</h1>
      </div>
      <div className="app-content">
        <h2 style={{ fontSize: 22, fontWeight: 700, margin: '0 0 4px' }}>
          กำลังสร้างวิดีโอของคุณ
        </h2>
        <p className="muted" style={{ margin: '0 0 16px' }}>
          แต่ละ Scene ทำงานแยกกัน หากมี Scene ล้มเหลว ระบบจะให้ลองใหม่เฉพาะ Scene นั้น
          {run && !isRunTerminal(run.status) && (
            <> · อัปเดตสถานะอัตโนมัติทุก {POLL_INTERVAL_MS / 1000} วินาที</>
          )}
        </p>

        {busy && !run && (
          <div style={{ textAlign: 'center', padding: 24 }}>
            <span className="spinner large" />
          </div>
        )}

        {error && (
          <>
            <div className="danger">{error}</div>
            <button
              type="button"
              className="btn btn-outline"
              style={{ marginTop: 12 }}
              disabled={busy}
              onClick={() => void start()}
            >
              ลองอีกครั้ง
            </button>
          </>
        )}

        {run && (
          <>
            <div className="card">
              <div className="row between">
                <strong>R2V {preview.resolution}</strong>
                <Badge tone={statusTone(run.status)}>{statusLabel(run.status)}</Badge>
              </div>
              <div className="progress-track" style={{ marginTop: 12 }}>
                <div
                  className="progress-fill"
                  style={{ width: `${total === 0 ? 0 : (succeeded / total) * 100}%` }}
                />
              </div>
              <div className="muted small" style={{ marginTop: 8 }}>
                {succeeded} จาก {total} Scenes
              </div>
              <div className="muted small" style={{ marginTop: 8 }}>
                ประมาณการ {formatSatang(run.estimateSatang)} · ใช้จริง{' '}
                {formatSatang(run.actualSatang)}
              </div>
            </div>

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
          </>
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
            <strong>ยืนยันการลองใหม่</strong>
            <p className="small" style={{ lineHeight: 1.6, marginTop: 8 }}>
              การลองใหม่เฉพาะ Scene นี้อาจมีค่าใช้จ่ายเพิ่มเติม — Scene ที่สำเร็จแล้วจะไม่ถูกสร้างซ้ำ
            </p>
            <div className="row" style={{ marginTop: 16, justifyContent: 'flex-end' }}>
              <Button variant="ghost" onClick={() => setRetrySceneId(null)}>
                ยกเลิก
              </Button>
              <Button variant="primary" loading={busy} onClick={() => void confirmRetry()}>
                ยืนยันลองใหม่
              </Button>
            </div>
          </div>
        </div>
      )}

      <div className="bottom-action">
        <div className="bottom-action-inner">
          <button
            type="button"
            className="btn btn-primary"
            disabled={run?.status !== 'succeeded'}
            onClick={openResult}
          >
            ดูวิดีโอและใบเสร็จ
          </button>
        </div>
      </div>
    </>
  );
}
