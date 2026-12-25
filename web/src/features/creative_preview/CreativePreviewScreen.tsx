import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { Banner } from '../../shared/ui';
import { Button } from '../../shared/ui';
import { Icon } from '../../shared/ui';
import { LoadingState } from '../../shared/ui';
import {
  checkPromptQA,
  editComponent,
  getEstimate,
  getLatestPlan,
  refinePrompt,
  type PromptQAReportView,
} from './creativeRepository';
import { confirmAndGenerate } from '../generation/generationRepository';
import { creativePlanFromJson } from './creativePlan';
import { resolveThinkingProductTitle, useCreativePreview } from './CreativePreviewContext';
import { getProject } from '../projects/projectsRepository';
import { useWallet } from '../wallet/WalletContext';
import {
  MAX_PROMPT_CHARS,
  buildShotsFromScenes,
  parseHappyWanPrompt,
  updateShotInPrompt,
} from './parser/happyWanPromptParser';
import { runPromptLint, hasBlockingLintError } from './lint/promptLint';
import { AiThinkingView } from './components/AiThinkingView';
import { PromptPreflightQaCard } from './components/PromptPreflightQaCard';
import { ReferenceMappingBar } from './components/ReferenceMappingBar';
import { ShotTimeline } from './components/ShotTimeline';
import { RawPromptEditor } from './components/RawPromptEditor';
import { AiRefineBar } from './components/AiRefineBar';
import { CostAndConfirmPanel } from './components/CostAndConfirmPanel';

type StudioMode = 'structured' | 'raw';

export function CreativePreviewScreen() {
  const navigate = useNavigate();
  const { projectId: routeProjectId } = useParams();
  const preview = useCreativePreview();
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
  const refineAbortRef = useRef<AbortController | null>(null);
  const refineTimerRef = useRef<number | null>(null);
  const qaAbortRef = useRef<AbortController | null>(null);

  const parsed = useMemo(
    () => parseHappyWanPrompt(plan.videoPrompt),
    [plan.videoPrompt],
  );

  const effectiveShots = useMemo(
    () =>
      parsed.shots.length > 0
        ? parsed.shots
        : buildShotsFromScenes(plan.scenes, plan.audio),
    [parsed.shots, plan.scenes, plan.audio],
  );

  const hasStructuredView = parsed.parsedOk || effectiveShots.length > 0;

  // URL-first hydration (ADR-05): when the route carries a projectId that
  // differs from the in-memory plan, load the project + latest plan from the
  // backend so a page refresh restores the full state.
  useEffect(() => {
    if (!routeProjectId || preview.isLoading) return;
    if (plan.projectId === routeProjectId) return;
    const controller = new AbortController();
    setHydrating(true);
    setHydrationError(null);
    void Promise.all([
      getProject(routeProjectId, controller.signal),
      getLatestPlan(routeProjectId, controller.signal),
    ])
      .then(([project, latestPlan]) => {
        preview.loadPlan(latestPlan, project.referenceImages ?? []);
        setHydrating(false);
      })
      .catch((error) => {
        if (error instanceof DOMException && error.name === 'AbortError') return;
        setHydrating(false);
        setHydrationError(
          error instanceof ApiException
            ? error.message
            : 'โหลด Creative Preview ไม่สำเร็จ',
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

  // Graceful fallback: only open Raw Prompt automatically when neither the
  // Happy Wan prompt text nor structured plan.scenes provide shot cards.
  useEffect(() => {
    if (!hasStructuredView && mode === 'structured') {
      setMode('raw');
      setFallbackNoticed(true);
    }
  }, [hasStructuredView, mode]);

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
    getEstimate(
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
      }),
    [
      plan.videoPrompt,
      parsed,
      preview.referenceImages.length,
      preview.durationSeconds,
    ],
  );

  const cancelThinking = useCallback(() => {
    // Abort the in-flight generatePreview request registered by
    // ProductInputScreen, then return to the input form.
    preview.cancelPreview();
    preview.failPreview('ยกเลิกการสร้าง Prompt แล้ว');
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
        <LoadingState label="กำลังโหลด Creative Preview จากโปรเจกต์..." />
      </div>
    );
  }

  if (hydrationError) {
    return (
      <div className="app-content studio">
        <div className="ui-card ui-card--pad-md">
          <strong>โหลด Creative Preview ไม่สำเร็จ</strong>
          <p>{hydrationError}</p>
          <Button variant="outline" onClick={() => navigate('/projects')}>
            กลับไปโปรเจกต์
          </Button>
        </div>
      </div>
    );
  }

  if (preview.previewError) {
    return (
      <div className="app-content studio">
        <div className="ui-card ui-card--pad-md">
          <strong>สร้าง Creative Preview ไม่สำเร็จ</strong>
          <p>{preview.previewError}</p>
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
      const result = await editComponent({
        projectId: plan.projectId,
        componentId: 'video_prompt',
        content: nextContent,
        expectedVersion: 0,
      });
      const planJson = result.plan as Record<string, unknown> | undefined;
      if (planJson) {
        preview.applyPlanUpdate(
          creativePlanFromJson(planJson, estimateSatang),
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
    const nextRaw = updateShotInPrompt(plan.videoPrompt, shotIndex, patch);
    if (nextRaw === plan.videoPrompt) return;
    // Local edit pushes one undo entry; the backend save reuses the same
    // content so the stale closure can never overwrite the user's edit.
    preview.updatePromptLocal(nextRaw);
    void saveRawPrompt(nextRaw);
  }

  function startRefine(feedback: string) {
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
    void refinePrompt(plan.projectId, feedback, controller.signal)
      .then((refined) => {
        preview.applyPlanUpdate(refined);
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

  async function confirmGenerate() {
    setBusy(true);
    setActionError(null);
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
      const run = await confirmAndGenerate({
        projectId: plan.projectId,
        planRevision: plan.revision,
        idempotencyKey: `confirm-${plan.projectId}-${plan.revision}`,
        aspectRatio: '9:16',
        resolution: preview.resolution,
        generateAudio: true,
        durationSeconds: preview.durationSeconds,
        references,
      });
      // Sync the shared wallet context so the sidebar/pill reflect the
      // reservation immediately.
      await refreshWallet();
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
      setBusy(false);
    }
  }

  function setDuration(value: number) {
    preview.setGenerationSettings(
      Math.min(45, Math.max(2, value)),
      preview.resolution,
    );
  }

  const totalShotSeconds = useMemo(
    () => plan.scenes.reduce((sum, s) => sum + (s.durationSeconds || 0), 0),
    [plan.scenes],
  );

  return (
    <div className="app-content studio">
      {/* Mode & Status Toolbar Card (matching Warm Editorial Studio mockup) */}
      <div className="ui-card studio-toolbar-card">
        <div className="studio-toolbar__left">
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
          <span className="studio-rev-badge">
            Rev {plan.revision} · {plan.status === 'approved' ? 'อนุมัติแล้ว' : 'แบบร่าง'}
          </span>
        </div>

        <div className="studio-toolbar__actions">
          <span
            className={`studio-char-counter${plan.videoPrompt.length > MAX_PROMPT_CHARS ? ' studio-char-counter--over' : ''}`}
          >
            {plan.videoPrompt.length.toLocaleString('th-TH')} / 25,000 ตัวอักษร
          </span>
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
          <PromptPreflightQaCard
            result={lintResult}
            onAutoFix={(issueMessage) => startRefine(`แก้จุดนี้ให้: ${issueMessage}`)}
            projectId={plan.projectId}
            qaReport={qaReport}
            qaError={qaError}
            qaChecking={qaChecking}
            onRunQACheck={() => void runQACheck()}
          />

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
                  <span className="studio-pill-muted">Reels · 9:16</span>
                </div>
                <p className="studio-overview-text">
                  {parsed.overview.trim().length > 0
                    ? parsed.overview
                    : plan.concept}
                </p>
                {(plan.visualDirection.trim().length > 0 ||
                  parsed.sceneAndSubject.trim().length > 0 ||
                  plan.character.trim().length > 0) && (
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
                  </div>
                )}
                <p className="studio-card__footnote">
                  * กฎฟิสิกส์ (Physics Locks) และ Negative Prompt ถูกล็อกไว้เบื้องหลังอัตโนมัติ — เปิดดู/แก้ได้ในโหมด <strong>Raw Prompt</strong>
                </p>
              </section>

              <section
                className="ui-card studio-card"
                aria-label="การจับคู่รูปอ้างอิง"
              >
                <div className="studio-card__header">
                  <div>
                    <h3 className="studio-section-title">
                      จับคู่รูปอ้างอิง (@Image Reference Mapping)
                    </h3>
                    <p className="studio-card__subtitle">
                      ดูได้ทันทีว่าแต่ละรหัส <code>@Image</code> ใช้กับรูปไหน และให้ AI คงอะไร/ละเว้นอะไร
                    </p>
                  </div>
                  <span className="studio-pill-success">R2V Only · ไม่สร้างภาพใหม่</span>
                </div>
                <ReferenceMappingBar
                  referenceImages={preview.referenceImages}
                  mappings={parsed.refMappings}
                />
              </section>

              <section
                className="studio-timeline-section"
                aria-label="Shot-by-shot timeline"
              >
                <div className="studio-timeline-section__header">
                  <div>
                    <h3 className="studio-section-title">
                      ไทม์ไลน์แต่ละช็อต (Shot-by-Shot Timeline)
                    </h3>
                    <p className="studio-card__subtitle">
                      กด <strong>“แก้ไขช็อตนี้”</strong> เพื่อปรับบทพูดภาษาไทยหรือมุมกล้องเฉพาะช็อตได้ทันที — ข้อมูล sync กับ Raw Prompt 100%
                    </p>
                  </div>
                  {effectiveShots.length > 0 && (
                    <span className="studio-pill-primary tabular-nums">
                      {effectiveShots.length} ช็อต ·{' '}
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
