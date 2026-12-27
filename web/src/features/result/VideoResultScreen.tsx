import { useCallback, useEffect, useMemo, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import { Badge, Button, EmptyState, ErrorState, Icon, LoadingState } from '../../shared/ui';
import { getProject } from '../projects/projectsRepository';
import {
  getRun,
  listProjectRuns,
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
                <Button variant="outline" onClick={() => navigate('/projects')}>
                  ไปที่โปรเจกต์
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

  return (
    <>
      <div className="app-content">
        {runs.length > 1 && (
          <section
            className="result-versions"
            aria-label="ประวัติวิดีโอในโปรเจกต์นี้"
          >
            <div className="result-versions__title">
              ประวัติวิดีโอในโปรเจกต์นี้ ({runs.length} เวอร์ชัน)
            </div>
            <div className="result-versions__list">
              {runs.map((item, idx) => {
                const versionNum = runs.length - idx;
                const badge = runBadgeInfo(item);
                const active = item.id === run.id;
                const dateLabel = formatRunDate(item.createdAt);
                return (
                  <button
                    key={item.id}
                    type="button"
                    className={`result-version-pill${active ? ' active' : ''}`}
                    aria-pressed={active}
                    onClick={() => setSelectedRunId(item.id)}
                  >
                    <span className="result-version-pill__head">
                      <span>เวอร์ชัน {versionNum}</span>
                      <Badge tone={badge.tone}>{badge.label}</Badge>
                    </span>
                    <span className="result-version-pill__meta tabular-nums">
                      {item.planRevision ? `Prompt Rev ${item.planRevision}` : item.id}
                      {dateLabel ? ` · ${dateLabel}` : ''}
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
                  <Button variant="primary" onClick={() => navigate(promptPath)}>
                    ปรับ Prompt / รูป แล้วสร้างใหม่
                  </Button>
                }
              />
            )}
          </div>

          <div className="card">
            <strong>ใบเสร็จการใช้งาน</strong>
            <div style={{ marginTop: 8 }}>
              <div className="result-receipt-row">
                <span>รหัสงาน</span>
                <strong className="small">{receipt.runId}</strong>
              </div>
              {run.planRevision !== undefined && (
                <div className="result-receipt-row">
                  <span>Prompt เวอร์ชัน</span>
                  <strong>Rev {run.planRevision}</strong>
                </div>
              )}
              <div className="result-receipt-row">
                <span>ประมาณการเดิม</span>
                <strong>{formatSatang(receipt.estimateSatang)}</strong>
              </div>
              <div className="result-receipt-row">
                <span>ค่าใช้จ่ายจริง</span>
                <strong>{formatSatang(receipt.actualSatang)}</strong>
              </div>
              <div className="result-receipt-row">
                <span>คืนเงินเข้ากระเป๋า</span>
                <strong style={{ color: 'var(--color-success)' }}>
                  {formatSatang(receipt.refundedSatang)}
                </strong>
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
            onClick={() => navigate('/projects')}
          >
            กลับไปโปรเจกต์
          </button>
          {projectId && (
            <button
              type="button"
              className="btn btn-outline"
              onClick={() => navigate(promptPath)}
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
