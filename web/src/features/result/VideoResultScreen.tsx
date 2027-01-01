import { useCallback, useEffect, useMemo, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import { Badge, Button, EmptyState, ErrorState, Icon, LoadingState } from '../../shared/ui';
import { getProject } from '../projects/projectsRepository';
import {
  getRun,
  listProjectRuns,
  updateRunNote,
  type GenerationRunView,
} from '../generation/generationRepository';
import {
  computeReceiptSatang,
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

function formatRunDate(iso?: string): string {
  if (!iso) return '';
  const ms = Date.parse(iso);
  if (!Number.isFinite(ms)) return '';
  const d = new Date(ms);
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  const mo = String(d.getMonth() + 1).padStart(2, '0');
  return `${dd}/${mo} ${hh}:${mm}`;
}

function runBadgeInfo(r: GenerationRunView): {
  label: string;
  tone: 'success' | 'warning' | 'danger' | 'primary' | 'neutral';
} {
  const hasOutput = getSucceededSceneOutputs(r).length > 0;
  if (r.status === 'succeeded' || hasOutput) return { label: 'สำเร็จ', tone: 'success' };
  if (r.status === 'processing' || r.status === 'submitted' || r.status === 'queued') {
    return { label: 'กำลังสร้าง', tone: 'primary' };
  }
  if (r.status === 'failed' || r.status === 'cancelled') {
    return { label: 'ไม่สำเร็จ', tone: 'danger' };
  }
  return { label: r.status, tone: 'neutral' };
}

function pickInitialRunId(
  items: GenerationRunView[],
  preferredId?: string,
): string | null {
  if (preferredId && items.some((r) => r.id === preferredId)) return preferredId;
  const firstWithVideo = items.find((r) => getSucceededSceneOutputs(r).length > 0);
  return firstWithVideo?.id ?? items[0]?.id ?? null;
}

export function VideoResultScreen() {
  const navigate = useNavigate();
  const location = useLocation();
  const { projectId } = useParams();
  const initialStateRun = projectId
    ? readRunFromLocation(location.state)
    : (readRunFromLocation(location.state) ?? readRunFromSessionStorage());
  const [runs, setRuns] = useState<GenerationRunView[]>(() =>
    initialStateRun ? [initialStateRun] : [],
  );
  const [selectedRunId, setSelectedRunId] = useState<string | null>(
    () => initialStateRun?.id ?? null,
  );
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [activeOutput, setActiveOutput] = useState(0);
  const [noteDraft, setNoteDraft] = useState('');
  const [savingNote, setSavingNote] = useState(false);
  const [noteError, setNoteError] = useState<string | null>(null);
  const [noteSaved, setNoteSaved] = useState(false);

  const run = useMemo(() => {
    if (runs.length === 0) return null;
    if (selectedRunId) {
      const matched = runs.find((r) => r.id === selectedRunId);
      if (matched) return matched;
    }
    return runs[0];
  }, [runs, selectedRunId]);

  const outputs = useMemo(
    () => (run ? getSucceededSceneOutputs(run) : []),
    [run],
  );

  useEffect(() => {
    setActiveOutput(0);
  }, [run?.id]);

  useEffect(() => {
    setNoteDraft(run?.userNote ?? '');
    setNoteError(null);
    setNoteSaved(false);
  }, [run?.id, run?.userNote]);

  async function handleSaveNote() {
    if (!run || savingNote) return;
    setSavingNote(true);
    setNoteError(null);
    setNoteSaved(false);
    try {
      const updated = await updateRunNote(run.id, noteDraft);
      setRuns((prev) =>
        prev.map((item) => (item.id === updated.id ? updated : item)),
      );
      setNoteDraft(updated.userNote);
      setNoteSaved(true);
    } catch (error) {
      setNoteError(
        error instanceof ApiException ? error.message : 'บันทึกโน้ตไม่สำเร็จ',
      );
    } finally {
      setSavingNote(false);
    }
  }

  const loadRuns = useCallback(
    async (signal?: AbortSignal) => {
      if (!projectId) return;
      const stateRun = readRunFromLocation(location.state);
      if (!stateRun) {
        setLoading(true);
      }
      setLoadError(null);
      try {
        const listed = await listProjectRuns(projectId, signal);
        if (listed.length > 0) {
          setRuns(listed);
          setSelectedRunId((prev) =>
            pickInitialRunId(listed, stateRun?.id ?? prev ?? undefined),
          );
          setLoading(false);
          return;
        }
        // Fallback for older runs if the list endpoint returns empty.
        if (stateRun) {
          setRuns([stateRun]);
          setSelectedRunId(stateRun.id);
          setLoading(false);
          return;
        }
        const project = await getProject(projectId, signal);
        if (!project.latestRunId) {
          setLoading(false);
          return;
        }
        const loaded = await getRun(project.latestRunId, signal);
        setRuns([loaded]);
        setSelectedRunId(loaded.id);
        setLoading(false);
      } catch (error) {
        if (error instanceof DOMException && error.name === 'AbortError') return;
        // Fallback to single run fetch when list endpoint is unavailable.
        if (stateRun) {
          setRuns([stateRun]);
          setSelectedRunId(stateRun.id);
          setLoading(false);
          return;
        }
        try {
          const project = await getProject(projectId, signal);
          if (project.latestRunId) {
            const loaded = await getRun(project.latestRunId, signal);
            setRuns([loaded]);
            setSelectedRunId(loaded.id);
            setLoading(false);
            return;
          }
          setLoading(false);
        } catch (fallbackErr) {
          if (fallbackErr instanceof DOMException && fallbackErr.name === 'AbortError') {
            return;
          }
          setLoading(false);
          setLoadError(
            error instanceof ApiException ? error.message : 'โหลดผลลัพธ์ไม่สำเร็จ',
          );
        }
      }
    },
    [projectId, location.state],
  );

  // URL-first hydration: always resolve the project's full run history so the
  // user can switch back to earlier generated videos anytime within retention.
  useEffect(() => {
    if (!projectId) return;
    const controller = new AbortController();
    void loadRuns(controller.signal);
    return () => controller.abort();
  }, [projectId, loadRuns]);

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
            onRetry={() => void loadRuns()}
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
  const currentOutput = outputs[activeOutput] ?? outputs[0];
  const activeRunIdx = runs.findIndex((r) => r.id === run.id);
  const activeTakeNumber = activeRunIdx >= 0 ? runs.length - activeRunIdx : 1;
  const genCostSatang =
    receipt.actualSatang > 0 ? receipt.actualSatang : receipt.estimateSatang;
  const noteDirty = noteDraft.trim() !== (run.userNote ?? '').trim();
  const resolutionLabel = run.resolution
    ? `${run.resolution}${run.aspectRatio ? ` · ${run.aspectRatio}` : ''}`
    : run.aspectRatio || '—';

  return (
    <>
      <div className="app-content">
        {runs.length > 0 && (
          <section
            className="result-versions"
            aria-label="ประวัติวิดีโอในโปรเจกต์นี้"
          >
            <div className="result-versions__title">
              ประวัติวิดีโอในโปรเจกต์นี้ ({runs.length} Take)
            </div>
            <div className="result-versions__list">
              {runs.map((item, idx) => {
                const takeNum = runs.length - idx;
                const badge = runBadgeInfo(item);
                const active = item.id === run.id;
                const dateLabel = formatRunDate(item.createdAt);
                const hasNote = (item.userNote ?? '').trim().length > 0;
                return (
                  <button
                    key={item.id}
                    type="button"
                    className={`result-version-pill${active ? ' active' : ''}`}
                    aria-pressed={active}
                    onClick={() => setSelectedRunId(item.id)}
                  >
                    <span className="result-version-pill__head">
                      <span>Take {takeNum}</span>
                      <Badge tone={badge.tone}>{badge.label}</Badge>
                    </span>
                    <span className="result-version-pill__meta tabular-nums">
                      {item.planRevision ? `Prompt Rev ${item.planRevision}` : item.id}
                      {dateLabel ? ` · ${dateLabel}` : ''}
                      {hasNote ? ' · มีโน้ต' : ''}
                    </span>
                  </button>
                );
              })}
            </div>
          </section>
        )}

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
                title="เวอร์ชันนี้ยังไม่มีวิดีโอที่สำเร็จ"
                description={
                  runs.length > 1
                    ? 'ลองเลือกดูเวอร์ชันอื่นด้านบน หรือกลับไปปรับ Prompt เพื่อสร้างใหม่'
                    : 'ลองกลับไปปรับ Prompt หรือรูปอ้างอิงแล้วสร้างวิดีโอใหม่อีกครั้ง'
                }
                action={
                  <Button variant="primary" onClick={() => navigate(promptPath, { state: promptState })}>
                    ปรับ Prompt / รูป แล้วสร้างใหม่
                  </Button>
                }
              />
            )}
          </div>

          <div className="card result-summary-card">
            <strong>ข้อมูล Take {activeTakeNumber}</strong>
            <div style={{ marginTop: 8 }}>
              <div className="result-receipt-row">
                <span>Take ID</span>
                <strong className="small tabular-nums">{receipt.runId}</strong>
              </div>
              {run.planRevision !== undefined && (
                <div className="result-receipt-row">
                  <span>Prompt เวอร์ชัน</span>
                  <strong>Rev {run.planRevision}</strong>
                </div>
              )}
              <div className="result-receipt-row">
                <span>ความละเอียด</span>
                <strong>{resolutionLabel}</strong>
              </div>
              <div className="result-receipt-row">
                <span>ความยาววิดีโอ</span>
                <strong>
                  {run.durationSeconds && run.durationSeconds > 0
                    ? `${run.durationSeconds} วินาที`
                    : '—'}
                </strong>
              </div>
              <div className="result-receipt-row">
                <span>ค่าสร้างวิดีโอ</span>
                <strong>
                  {formatSatang(genCostSatang)}
                  {receipt.refundedSatang > 0 && (
                    <span
                      className="small"
                      style={{ color: 'var(--color-success)', marginLeft: 6, fontWeight: 500 }}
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
                      <div className="muted small">ไม่มีข้อมูลรูปอ้างอิงสำหรับ Take นี้</div>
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

            <div className="result-summary-section">
              <label className="result-summary-section__label" htmlFor="take-note-input">
                โน้ต / Feedback สำหรับ Take นี้
              </label>
              <textarea
                id="take-note-input"
                className="result-note-box"
                rows={3}
                maxLength={2000}
                placeholder="จดข้อบกพร่องหรือสิ่งที่อยากแก้ เช่น จังหวะพูดเร็วไป, มือเพี้ยนช่วงวินาทีที่ 6, ชอบมุมกล้องช็อตแรก..."
                value={noteDraft}
                onChange={(e) => {
                  setNoteDraft(e.target.value);
                  setNoteSaved(false);
                }}
              />
              {noteError && (
                <div className="danger small" role="alert">
                  {noteError}
                </div>
              )}
              <div className="result-note-actions">
                <span className="muted small">
                  {noteSaved ? 'บันทึกโน้ตแล้ว' : `${noteDraft.length} / 2000`}
                </span>
                <Button
                  variant="primary"
                  size="sm"
                  loading={savingNote}
                  disabled={!noteDirty}
                  onClick={() => void handleSaveNote()}
                >
                  บันทึกโน้ต
                </Button>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div className="bottom-action">
        <div className="bottom-action-inner">
          <button
            type="button"
            className="btn btn-outline"
            onClick={() => navigate('/videos')}
          >
            กลับไปวิดีโอของฉัน
          </button>
          {projectId && (
            <button
              type="button"
              className="btn btn-outline"
              onClick={() => navigate(promptPath, { state: promptState })}
            >
              ปรับ Prompt / รูป แล้วสร้างใหม่
            </button>
          )}
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => navigate('/create')}
          >
            สร้างโปรเจกต์ใหม่
          </button>
        </div>
      </div>
    </>
  );
}
