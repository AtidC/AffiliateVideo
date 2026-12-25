import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import { useCreativePreview } from '../creative_preview/CreativePreviewContext';
import { VIDEO_FORMAT } from '../creative_preview/creativeRepository';
import {
  confirmAndGenerate,
  pollRun,
  retryScene,
  type GenerationRunView,
} from './generationRepository';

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

export function GenerationProgressScreen() {
  const navigate = useNavigate();
  const preview = useCreativePreview();
  const [run, setRun] = useState<GenerationRunView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const startedRef = useRef(false);

  const start = useCallback(async () => {
    const plan = preview.plan;
    if (plan.projectId.length === 0) {
      setError('ไม่พบโปรเจกต์ กรุณาสร้าง Creative Preview ใหม่');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      let result = await confirmAndGenerate({
        projectId: plan.projectId,
        planRevision: plan.revision,
        idempotencyKey: `confirm-${plan.projectId}-${plan.revision}`,
        aspectRatio: VIDEO_FORMAT,
        resolution: preview.resolution,
        generateAudio: true,
        durationSeconds: preview.durationSeconds,
        references: preview.referenceImages.map((url) => ({
          type: 'product_image',
          url,
        })),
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
    preview.plan,
    preview.durationSeconds,
    preview.referenceImages,
    preview.resolution,
  ]);

  useEffect(() => {
    if (startedRef.current) return;
    startedRef.current = true;
    void start();
  }, [start]);

  async function retry(sceneId: string) {
    if (!run) return;
    setBusy(true);
    try {
      const updated = await retryScene(run.id, sceneId);
      setRun(updated);
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'เกิดข้อผิดพลาด กรุณาลองอีกครั้ง');
    } finally {
      setBusy(false);
    }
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
                <span className="chip static">{statusLabel(run.status)}</span>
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
                        onClick={() => void retry(scene.sceneId)}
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

      <div className="bottom-action">
        <div className="bottom-action-inner">
          <button
            type="button"
            className="btn btn-primary"
            disabled={run?.status !== 'succeeded'}
            onClick={() => navigate('/result')}
          >
            ดูตัวอย่างผลลัพธ์
          </button>
        </div>
      </div>
    </>
  );
}
