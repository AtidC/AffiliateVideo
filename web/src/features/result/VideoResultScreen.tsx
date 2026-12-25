import { useEffect, useMemo, useState } from 'react';
import { useLocation, useNavigate, useParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { formatSatang } from '../../core/utils/money';
import { Button } from '../../shared/ui';
import { EmptyState } from '../../shared/ui';
import { ErrorState } from '../../shared/ui';
import { Icon } from '../../shared/ui';
import { LoadingState } from '../../shared/ui';
import { getProject } from '../projects/projectsRepository';
import { getRun, type GenerationRunView } from '../generation/generationRepository';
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

export function VideoResultScreen() {
  const navigate = useNavigate();
  const location = useLocation();
  const { projectId } = useParams();
  // sessionStorage is only a fallback for the legacy /result route: when the
  // URL carries a projectId, the run must come from that project, never from
  // a previous project's cached run.
  const [run, setRun] = useState<GenerationRunView | null>(() =>
    projectId ? readRunFromLocation(location.state) : readRunFromLocation(location.state) ?? readRunFromSessionStorage(),
  );
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const outputs = useMemo(
    () => (run ? getSucceededSceneOutputs(run) : []),
    [run],
  );
  const [activeOutput, setActiveOutput] = useState(0);

  useEffect(() => {
    setActiveOutput(0);
  }, [run]);

  // URL-first hydration: when the route carries a projectId, always resolve
  // the run from that project (re-hydrating whenever projectId changes).
  useEffect(() => {
    if (!projectId) return;
    const stateRun = readRunFromLocation(location.state);
    if (stateRun) {
      setRun(stateRun);
      setLoading(false);
      setLoadError(null);
      return;
    }
    const controller = new AbortController();
    setLoading(true);
    setLoadError(null);
    void getProject(projectId, controller.signal)
      .then((project) => {
        if (!project.latestRunId) {
          setLoading(false);
          return;
        }
        return getRun(project.latestRunId, controller.signal).then((loaded) => {
          setRun(loaded);
          setLoading(false);
        });
      })
      .catch((error) => {
        if (error instanceof DOMException && error.name === 'AbortError') return;
        setLoading(false);
        setLoadError(
          error instanceof ApiException ? error.message : 'โหลดผลลัพธ์ไม่สำเร็จ',
        );
      });
    return () => controller.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, location.state]);

  if (loading) {
    return (
      <>
        <div className="app-bar">
          <h1>ผลลัพธ์</h1>
        </div>
        <div className="app-content">
          <LoadingState label="กำลังโหลดผลลัพธ์..." />
        </div>
      </>
    );
  }

  if (!run) {
    return (
      <>
        <div className="app-bar">
          <h1>ผลลัพธ์</h1>
        </div>
        <div className="app-content">
          {loadError ? (
            <ErrorState
              title="โหลดผลลัพธ์ไม่สำเร็จ"
              description={loadError}
              onRetry={() => {
                setLoadError(null);
                setRun(null);
                if (projectId) {
                  // Re-trigger the hydration effect by clearing the run.
                  void getProject(projectId)
                    .then((project) =>
                      project.latestRunId ? getRun(project.latestRunId) : null,
                    )
                    .then((loaded) => {
                      if (loaded) setRun(loaded);
                    })
                    .catch((error) =>
                      setLoadError(
                        error instanceof ApiException
                          ? error.message
                          : 'โหลดผลลัพธ์ไม่สำเร็จ',
                      ),
                    );
                }
              }}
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
      </>
    );
  }

  const receipt = computeReceiptSatang(run);
  const currentOutput = outputs[activeOutput] ?? outputs[0];

  return (
    <>
      <div className="app-bar">
        <h1>ผลลัพธ์</h1>
      </div>
      <div className="app-content">
        <h2 style={{ fontSize: 22, fontWeight: 700, margin: '0 0 12px' }}>
          วิดีโอของคุณพร้อมแล้ว
        </h2>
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
                  <div className="result-scene-switcher" aria-label="เลือกคลิปแต่ละ Scene">
                    {outputs.map((_, index) => (
                      <Button
                        key={index}
                        variant={index === activeOutput ? 'primary' : 'outline'}
                        size="sm"
                        onClick={() => setActiveOutput(index)}
                      >
                        <Icon name="video" size={14} />
                        Scene {index + 1}
                      </Button>
                    ))}
                  </div>
                )}
                <div className="row" style={{ marginTop: 12, justifyContent: 'center' }}>
                  <a
                    href={currentOutput}
                    download
                    className="ui-btn ui-btn--outline ui-btn--sm"
                    style={{ textDecoration: 'none' }}
                  >
                    <Icon name="download" size={14} />
                    ดาวน์โหลดวิดีโอ (.mp4)
                  </a>
                </div>
              </>
            ) : (
              <EmptyState
                title="ยังไม่มีคลิปที่สำเร็จ"
                description="Run นี้ยังไม่มี Scene ที่สร้างสำเร็จ ลองกลับไปหน้า Generate เพื่อลองใหม่เฉพาะ Scene ที่ล้มเหลว"
                action={
                  <Button variant="outline" onClick={() => navigate(-1)}>
                    กลับไปหน้า Generate
                  </Button>
                }
              />
            )}
          </div>

          <div className="card">
            <strong>ใบเสร็จการใช้งาน (จริงจาก Backend)</strong>
            <div style={{ marginTop: 8 }}>
              <div className="result-receipt-row">
                <span>รหัสงาน (Run ID)</span>
                <strong className="small">{receipt.runId}</strong>
              </div>
              <div className="result-receipt-row">
                <span>ประมาณการเดิม (Estimate)</span>
                <strong>{formatSatang(receipt.estimateSatang)}</strong>
              </div>
              <div className="result-receipt-row">
                <span>ค่าใช้จ่ายจริง (Actual)</span>
                <strong>{formatSatang(receipt.actualSatang)}</strong>
              </div>
              <div className="result-receipt-row">
                <span>คืนเงินเข้ากระเป๋า (Released)</span>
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
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => navigate('/create')}
          >
            สร้างวิดีโอใหม่
          </button>
        </div>
      </div>
    </>
  );
}
