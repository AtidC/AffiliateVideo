import { useCallback, useEffect, useMemo, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import { Button, EmptyState, ErrorState, Icon, LoadingState } from '../../shared/ui';
import { getProject } from '../projects/projectsRepository';
import {
  getRun,
  listProjectRuns,
  type GenerationRunView,
} from '../generation/generationRepository';
import {
  computeReceiptSatang,
  formatDisplayVideoId,
  getSucceededSceneOutputs,
} from '../generation/generationHelpers';

const LAST_RUN_STORAGE_KEY = 'affiliatevideo:last-run';

function readRunFromLocation(state: unknown): GenerationRunView | null {
  if (
    state &&
    typeof state === 'object' &&
    'run' in state &&
    (state as { run?: unknown }).run &&
    typeof (state as { run: unknown }).run === 'object'
  ) {
    return (state as { run: GenerationRunView }).run;
  }
  return null;
}

function readRunFromSessionStorage(): GenerationRunView | null {
  try {
    const raw = window.sessionStorage.getItem(LAST_RUN_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as GenerationRunView;
    if (typeof parsed.id === 'string' && Array.isArray(parsed.scenes)) {
      return parsed;
    }
    return null;
  } catch {
    return null;
  }
}

export function VideoResultScreen() {
  const navigate = useNavigate();
  const location = useLocation();
  const { projectId } = useParams();
  const initialStateRun = projectId
    ? readRunFromLocation(location.state)
    : (readRunFromLocation(location.state) ?? readRunFromSessionStorage());
  const [run, setRun] = useState<GenerationRunView | null>(() => initialStateRun);
  const [projectTitle, setProjectTitle] = useState('');
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [activeOutput, setActiveOutput] = useState(0);

  const outputs = useMemo(
    () => (run ? getSucceededSceneOutputs(run) : []),
    [run],
  );

  useEffect(() => {
    setActiveOutput(0);
  }, [run?.id]);

  const loadVideo = useCallback(
    async (signal?: AbortSignal) => {
      if (!projectId) return;
      const stateRun = readRunFromLocation(location.state);
      if (!stateRun) {
        setLoading(true);
      }
      setLoadError(null);
      try {
        const project = await getProject(projectId, signal);
        setProjectTitle(project.productTitle ?? '');
        if (project.latestRunId) {
          const loaded = await getRun(project.latestRunId, signal);
          setRun(loaded);
          setLoading(false);
          return;
        }
        const listed = await listProjectRuns(projectId, signal);
        if (listed.length > 0) {
          setRun(listed[0]);
        } else if (stateRun) {
          setRun(stateRun);
        }
        setLoading(false);
      } catch (error) {
        if (error instanceof DOMException && error.name === 'AbortError') return;
        try {
          const listed = await listProjectRuns(projectId, signal);
          if (listed.length > 0) {
            setRun(listed[0]);
            setLoading(false);
            return;
          }
        } catch (fallbackErr) {
          if (fallbackErr instanceof DOMException && fallbackErr.name === 'AbortError') {
            return;
          }
        }
        if (stateRun) {
          setRun(stateRun);
          setLoading(false);
          return;
        }
        setLoading(false);
        setLoadError(
          error instanceof ApiException ? error.message : 'โหลดผลลัพธ์ไม่สำเร็จ',
        );
      }
    },
    [projectId, location.state],
  );

  useEffect(() => {
    if (!projectId) return;
    const controller = new AbortController();
    void loadVideo(controller.signal);
    return () => controller.abort();
  }, [projectId, loadVideo]);

  const promptPath = projectId
    ? `/projects/${encodeURIComponent(projectId)}/prompt`
    : '/create';
  const promptState = projectId
    ? { from: `/projects/${encodeURIComponent(projectId)}/result` }
    : undefined;

  if (loading && !run) {
    return (
      <div className="app-content">
        <LoadingState label="กำลังโหลดผลลัพธ์..." />
      </div>
    );
  }

  if (!run) {
    return (
      <div className="app-content">
        {loadError ? (
          <ErrorState
            title="โหลดผลลัพธ์ไม่สำเร็จ"
            description={loadError}
            onRetry={() => void loadVideo()}
          />
        ) : (
          <EmptyState
            title="ยังไม่มีผลลัพธ์ให้แสดง"
            description="เริ่มจากการสร้างวิดีโอใหม่ หรือเปิดดูจากรายการโปรเจกต์ของคุณ"
            action={
              <div className="row">
                <Button variant="outline" onClick={() => navigate('/videos')}>
                  ไปที่วิดีโอของฉัน
                </Button>
                <Button variant="primary" onClick={() => navigate('/create')}>
                  สร้างวิดีโอใหม่
                </Button>
              </div>
            }
          />
        )}
      </div>
    );
  }

  const receipt = computeReceiptSatang(run);
  const displayVideoId = formatDisplayVideoId(receipt.runId);
  const currentOutput = outputs[activeOutput] ?? outputs[0];
  const genCostSatang =
    receipt.actualSatang > 0 ? receipt.actualSatang : receipt.estimateSatang;
  const resolutionLabel = run.resolution
    ? `${run.resolution}${run.aspectRatio ? ` · ${run.aspectRatio}` : ''}`
    : run.aspectRatio || '—';

  return (
    <>
      <div className="app-content m-result-page">
        <div className="result-grid">
          <div>
            {currentOutput ? (
              <>
                <div className="result-video-frame">
                  <video
                    key={currentOutput}
                    controls
                    playsInline
                    src={currentOutput}
                    aria-label="วิดีโอผลลัพธ์"
                  />
                </div>
                {outputs.length > 1 && (
                  <div className="result-scene-switcher" aria-label="เลือกคลิปแต่ละส่วน">
                    {outputs.map((_, index) => (
                      <Button
                        key={index}
                        variant={index === activeOutput ? 'primary' : 'outline'}
                        size="sm"
                        onClick={() => setActiveOutput(index)}
                      >
                        <Icon name="video" size={14} />
                        ส่วนที่ {index + 1}
                      </Button>
                    ))}
                  </div>
                )}
                <div
                  style={{
                    marginTop: 12,
                    display: 'flex',
                    flexDirection: 'column',
                    alignItems: 'center',
                    gap: 6,
                  }}
                >
                  <a
                    href={currentOutput}
                    download
                    className="ui-btn ui-btn--outline ui-btn--sm"
                    style={{ textDecoration: 'none' }}
                  >
                    <Icon name="download" size={14} />
                    ดาวน์โหลดวิดีโอ (.mp4)
                  </a>
                  <span className="muted small">
                    วิดีโอเก็บไว้ให้ดาวน์โหลดได้ 7 วันนับจากวันที่สร้าง
                  </span>
                </div>
              </>
            ) : (
              <EmptyState
                title="โปรเจกต์นี้ยังไม่มีวิดีโอที่สำเร็จ"
                description="ลองกลับไปปรับ Prompt หรือรูปอ้างอิงแล้วสร้างวิดีโอใหม่อีกครั้ง"
                action={
                  <Button variant="primary" onClick={() => navigate(promptPath, { state: promptState })}>
                    ปรับ Prompt / รูป แล้วสร้างใหม่
                  </Button>
                }
              />
            )}
          </div>

          <div className="card result-summary-card">
            <div className="result-summary-card__head">
              <strong>ข้อมูลวิดีโอ</strong>
              {displayVideoId && (
                <span className="result-summary-card__id tabular-nums">
                  {displayVideoId}
                </span>
              )}
            </div>
            <div className="result-receipt-grid">
              <div className="result-receipt-row">
                <span>Prompt</span>
                <strong>{run.planRevision !== undefined ? `Rev ${run.planRevision}` : '—'}</strong>
              </div>
              <div className="result-receipt-row">
                <span>ความละเอียด</span>
                <strong>{resolutionLabel}</strong>
              </div>
              <div className="result-receipt-row">
                <span>ความยาว</span>
                <strong>
                  {run.durationSeconds && run.durationSeconds > 0
                    ? `${run.durationSeconds} วินาที`
                    : '—'}
                </strong>
              </div>
              <div className="result-receipt-row">
                <span>ค่าสร้าง</span>
                <strong>
                  {formatSatang(genCostSatang)}
                  {receipt.refundedSatang > 0 && (
                    <span
                      className="small"
                      style={{ color: 'var(--color-success)', display: 'block', marginTop: 2, fontWeight: 500 }}
                    >
                      (คืนเงิน {formatSatang(receipt.refundedSatang)})
                    </span>
                  )}
                </strong>
              </div>
            </div>

            <div className="result-summary-section">
              {(() => {
                const imageRefs = run.references.filter(
                  (r) => r.type !== 'voice_audio' && r.type !== 'reference_video',
                );
                const videoRefs = run.references.filter((r) => r.type === 'reference_video');
                const audioRefs = run.references.filter((r) => r.type === 'voice_audio');
                return (
                  <>
                    <div className="result-summary-section__label">
                      รูปอ้างอิงที่ใช้ ({imageRefs.length} รูป)
                    </div>
                    {imageRefs.length > 0 ? (
                      <div className="result-refs-grid">
                        {imageRefs.map((ref, idx) => {
                          const isChar = ref.type === 'character_image';
                          return (
                            <a
                              key={`${ref.url}-${idx}`}
                              href={ref.url}
                              target="_blank"
                              rel="noreferrer"
                              className="result-ref-thumb"
                              title={isChar ? 'รูปตัวละคร' : `รูปสินค้า #${idx + 1}`}
                            >
                              <img
                                src={ref.url}
                                alt={isChar ? 'รูปตัวละคร' : `รูปสินค้า #${idx + 1}`}
                              />
                              {isChar && (
                                <span className="result-ref-thumb__badge">ตัวละคร</span>
                              )}
                            </a>
                          );
                        })}
                      </div>
                    ) : (
                      <div className="muted small">ไม่มีข้อมูลรูปอ้างอิงสำหรับวิดีโอนี้</div>
                    )}
                    {videoRefs.length > 0 && (
                      <div className="result-voice-ref">
                        <div className="result-summary-section__label">
                          วิดีโออ้างอิงที่ใช้ ({videoRefs.map((_, i) => `@Video${i + 1}`).join(', ')})
                        </div>
                        {videoRefs.map((ref, idx) => (
                          <div key={`${ref.url}-${idx}`} style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
                            <span className="muted small">@Video{idx + 1}</span>
                            <video
                              controls
                              playsInline
                              preload="metadata"
                              src={ref.url}
                              aria-label={`วิดีโออ้างอิง @Video${idx + 1}`}
                              style={{ width: '100%', maxHeight: 200, borderRadius: 10, background: '#111' }}
                            />
                          </div>
                        ))}
                      </div>
                    )}
                    {audioRefs.length > 0 && (
                      <div className="result-voice-ref">
                        <div className="result-summary-section__label">
                          เสียงอ้างอิงที่ใช้ ({audioRefs.map((_, i) => `@Audio${i + 1}`).join(', ')})
                        </div>
                        {audioRefs.map((ref, idx) => (
                          <div key={`${ref.url}-${idx}`} style={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                            {audioRefs.length > 1 && (
                              <span className="muted small">@Audio{idx + 1}</span>
                            )}
                            <audio
                              controls
                              preload="metadata"
                              src={ref.url}
                              aria-label={`เสียงอ้างอิง @Audio${idx + 1}`}
                              style={{ width: '100%' }}
                            />
                          </div>
                        ))}
                      </div>
                    )}
                  </>
                );
              })()}
            </div>
          </div>
        </div>
      </div>

      <footer className="m-result-footer" aria-label="การดำเนินการวิดีโอ">
        {currentOutput && (
          <button
            type="button"
            className="m-cta-lg"
            onClick={() => {
              const firstImageRef = run.references.find(
                (r) => r.type !== 'voice_audio' && r.type !== 'reference_video',
              );
              navigate('/editor', {
                state: {
                  initialVideos: [
                    {
                      id: run.id,
                      url: currentOutput,
                      label: projectTitle || 'วิดีโอ',
                      durationSeconds:
                        run.durationSeconds && run.durationSeconds > 0
                          ? run.durationSeconds
                          : 15,
                      thumbnailUrl: firstImageRef?.url ?? '',
                    },
                  ],
                },
              });
            }}
          >
            <Icon name="scissors" size={16} />
            เปิดใน Editor
          </button>
        )}
        <div className="m-result-footer__secondary">
          <button
            type="button"
            className="m-pill-btn"
            onClick={() => navigate('/videos')}
          >
            คลังวิดีโอ
          </button>
          {projectId && (
            <button
              type="button"
              className="m-pill-btn"
              onClick={() => navigate(promptPath, { state: promptState })}
            >
              แก้ Prompt
            </button>
          )}
          <button
            type="button"
            className="m-pill-btn"
            onClick={() => navigate('/create')}
          >
            สร้างใหม่
          </button>
        </div>
      </footer>
    </>
  );
}
