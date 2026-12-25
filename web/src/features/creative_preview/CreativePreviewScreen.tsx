import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import {
  approvePlan,
  editComponent,
  getEstimate,
  refinePrompt,
} from './creativeRepository';
import { creativePlanFromJson } from './creativePlan';
import { useCreativePreview } from './CreativePreviewContext';

export function CreativePreviewScreen() {
  const navigate = useNavigate();
  const preview = useCreativePreview();
  const { plan } = preview;
  const [promptDraft, setPromptDraft] = useState(plan.videoPrompt);
  const [feedback, setFeedback] = useState('');
  const [promptConfirmed, setPromptConfirmed] = useState(false);
  const [estimateSatang, setEstimateSatang] = useState(
    plan.estimatedCostSatang,
  );
  const [estimateReady, setEstimateReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);

  useEffect(() => {
    setPromptDraft(plan.videoPrompt);
    setPromptConfirmed(false);
  }, [plan.projectId, plan.revision, plan.videoPrompt]);

  useEffect(() => {
    let cancelled = false;
    setEstimateReady(false);
    if (plan.projectId.length === 0) {
      setEstimateSatang(0);
      return;
    }
    void getEstimate({
      projectId: plan.projectId,
      durationSeconds: preview.durationSeconds,
      resolution: preview.resolution,
    })
      .then((estimate) => {
        if (!cancelled) {
          setEstimateSatang(estimate);
          setEstimateReady(true);
        }
      })
      .catch((error) => {
        if (!cancelled) {
          setActionError(
            error instanceof ApiException
              ? error.message
              : 'คำนวณราคาไม่สำเร็จ',
          );
        }
      });
    return () => {
      cancelled = true;
    };
  }, [
    plan.projectId,
    plan.estimatedCostSatang,
    preview.durationSeconds,
    preview.resolution,
  ]);

  if (preview.isLoading) {
    return <CreativePreviewLoading preview={preview} />;
  }

  if (preview.previewError) {
    return (
      <>
        <div className="app-bar">
          <button
            type="button"
            className="icon-button"
            onClick={() => navigate('/create')}
            aria-label="กลับไปหน้า Product Input"
          >
            ←
          </button>
          <h1>Creative Preview</h1>
        </div>
        <div className="app-content">
          <div className="card danger-card">
            <strong>สร้าง Creative Preview ไม่สำเร็จ</strong>
            <p>{preview.previewError}</p>
            <button
              type="button"
              className="btn btn-outline"
              onClick={() => navigate('/create')}
            >
              กลับไปแก้ข้อมูล
            </button>
          </div>
        </div>
      </>
    );
  }

  async function savePrompt(): Promise<boolean> {
    const value = promptDraft.trim();
    if (!value) {
      setActionError('กรุณากรอก Video Prompt');
      return false;
    }
    setBusy(true);
    setActionError(null);
    try {
      const result = await editComponent({
        projectId: plan.projectId,
        componentId: 'video_prompt',
        content: value,
        expectedVersion: 0,
      });
      const planJson = result.plan as Record<string, unknown> | undefined;
      if (!planJson) throw new Error('missing plan');
      preview.loadPlan(
        creativePlanFromJson(planJson, estimateSatang),
        preview.referenceImages,
      );
      setPromptConfirmed(false);
      return true;
    } catch (error) {
      setActionError(
        error instanceof ApiException ? error.message : 'บันทึก Prompt ไม่สำเร็จ',
      );
      return false;
    } finally {
      setBusy(false);
    }

  }

  async function confirmPrompt() {
    if (await savePrompt()) setPromptConfirmed(true);
  }

  async function applyFeedback() {
    const value = feedback.trim();
    if (!value) {
      setActionError('กรุณาใส่ feedback ที่ต้องการให้ AI แก้');
      return;
    }
    setBusy(true);
    setActionError(null);
    try {
      const refined = await refinePrompt(plan.projectId, value);
      preview.loadPlan(refined, preview.referenceImages);
      setPromptDraft(refined.videoPrompt);
      setFeedback('');
      setPromptConfirmed(false);
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : 'ให้ AI แก้ Prompt ไม่สำเร็จ',
      );
    } finally {
      setBusy(false);
    }
  }

  async function confirmGenerate() {
    setBusy(true);
    setActionError(null);
    try {
      await approvePlan(plan.projectId);
      navigate('/progress');
    } catch (error) {
      setActionError(
        error instanceof ApiException
          ? error.message
          : 'ยืนยัน Prompt ไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    } finally {
      setBusy(false);
    }
  }

  function setDuration(value: number) {
    preview.setGenerationSettings(
      Math.min(45, Math.max(2, value)),
      preview.resolution,
    );
  }

  const canAfford = estimateReady && preview.walletSatang >= estimateSatang;

  return (
    <>
      <div className="app-bar">
        <button
          type="button"
          className="icon-button"
          onClick={() => navigate(-1)}
          aria-label="ย้อนกลับ"
        >
          ←
        </button>
        <h1>Video Prompt</h1>
      </div>
      <div className="app-content prompt-review">
        <div className="row" style={{ marginBottom: 16 }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <div className="muted small">REVISION {plan.revision}</div>
            <strong>{plan.productTitle}</strong>
          </div>
          <span className="chip static">Prompt Review</span>
        </div>

        <div className="card prompt-card">
          <div className="row between">
            <div>
              <strong>Video Prompt</strong>
              <div className="muted small">
                ตรวจและแก้ prompt ที่จะส่งให้ Happy Wan
              </div>
            </div>
            <span className="chip static">9:16</span>
          </div>
          <textarea
            className="text-field prompt-editor"
            value={promptDraft}
            onChange={(event) => {
              setPromptDraft(event.target.value);
              setPromptConfirmed(false);
            }}
            rows={14}
          />
          <button
            type="button"
            className="btn btn-outline"
            disabled={busy}
            onClick={() => void savePrompt()}
          >
            บันทึก Prompt นี้
          </button>
        </div>

        <div className="card">
          <strong>ให้ AI แก้ Prompt ตาม feedback</strong>
          <p className="muted small">
            เช่น “ทำให้ object อยู่กับที่มากขึ้น”, “ลดการใช้มือจับสินค้า”
          </p>
          <textarea
            className="text-field"
            value={feedback}
            onChange={(event) => setFeedback(event.target.value)}
            rows={4}
          />
          <button
            type="button"
            className="btn btn-outline"
            disabled={busy}
            onClick={() => void applyFeedback()}
          >
            ส่ง Feedback ให้ AI
          </button>
        </div>

        <div className="card">
          <strong>Reference Images</strong>
          <p className="muted small">
            รูปเหล่านี้จะถูกส่งเป็น R2V reference
          </p>
          <ReferenceImages images={preview.referenceImages} />
        </div>

        <div className="card">
          <strong>ตั้งค่าการ Generate</strong>
          <div className="settings-grid">
            <label>
              <span className="field-label">ความละเอียด</span>
              <select
                className="text-field"
                value={preview.resolution}
                onChange={(event) =>
                  preview.setGenerationSettings(
                    preview.durationSeconds,
                    event.target.value as '480p' | '720p',
                  )
                }
              >
                <option value="480p">480p</option>
                <option value="720p">720p</option>
              </select>
            </label>
            <label>
              <span className="field-label">ความยาว (2–45 วินาที)</span>
              <input
                className="text-field"
                type="number"
                min={2}
                max={45}
                value={preview.durationSeconds}
                onChange={(event) => setDuration(Number(event.target.value))}
              />
            </label>
          </div>
          <input
            type="range"
            min={2}
            max={45}
            value={preview.durationSeconds}
            onChange={(event) => setDuration(Number(event.target.value))}
            style={{ width: '100%', marginTop: 12 }}
          />
        </div>

        <div className="card cost-card">
          <div className="row between">
            <strong>ประมาณการค่าใช้จ่าย</strong>
            <strong>{formatSatang(estimateSatang)}</strong>
          </div>
          <div className="muted small" style={{ marginTop: 6 }}>
            {preview.resolution} · {preview.durationSeconds} วินาที
          </div>
          <hr />
          <div className="row between">
            <span>Wallet balance</span>
            <span>{formatSatang(preview.walletSatang)}</span>
          </div>
          <div className="row between" style={{ marginTop: 6 }}>
            <span>คงเหลือหลัง Generate</span>
            <span>{formatSatang(preview.walletSatang - estimateSatang)}</span>
          </div>
        </div>

        {actionError && <div className="danger">{actionError}</div>}
      </div>

      <div className="bottom-action">
        <div className="bottom-action-inner">
          {!promptConfirmed ? (
            <button
              type="button"
              className="btn btn-primary"
              disabled={busy || promptDraft.trim().length === 0}
              onClick={() => void confirmPrompt()}
            >
              ยืนยัน Prompt นี้
            </button>
          ) : (
            <button
              type="button"
              className="btn btn-primary"
              data-testid="confirmGenerateButton"
              disabled={busy || !canAfford}
              onClick={() => void confirmGenerate()}
            >
              ยืนยันและเริ่ม Generate
            </button>
          )}
        </div>
      </div>
    </>
  );
}

function CreativePreviewLoading(props: {
  preview: ReturnType<typeof useCreativePreview>;
}) {
  const { preview } = props;
  return (
    <>
      <div className="app-bar">
        <h1>กำลังสร้าง Video Prompt</h1>
      </div>
      <div className="app-content">
        <div className="card loading-card">
          <div className="row" style={{ alignItems: 'center', gap: 12 }}>
            <span className="spinner" />
            <div>
              <strong>Creative AI กำลังสร้าง Prompt</strong>
              <div className="muted">
                ใช้เวลาประมาณ 30–90 วินาที
              </div>
            </div>
          </div>
        </div>
        <ReferenceImages images={preview.referenceImages} />
      </div>
    </>
  );
}

function ReferenceImages(props: { images: string[] }) {
  if (props.images.length === 0) {
    return (
      <div className="muted small reference-empty">
        ยังไม่ได้เลือกภาพ Reference
      </div>
    );
  }
  return (
    <div className="reference-grid" aria-label="Selected reference images">
      {props.images.map((image, index) => (
        <img
          key={`${image}-${index}`}
          src={image}
          alt={`Reference ${index + 1}`}
          loading="lazy"
        />
      ))}
    </div>
  );
}
