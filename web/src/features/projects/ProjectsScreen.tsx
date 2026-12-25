import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { Badge } from '../../shared/ui';
import { EmptyState } from '../../shared/ui';
import { ErrorState } from '../../shared/ui';
import { LoadingState } from '../../shared/ui';
import { listProjects, type ProjectSummary } from './projectsRepository';
import {
  projectActionTarget,
  projectStatusLabel,
  projectStatusTone,
} from './projectHelpers';

const STATUS_FILTERS = [
  { value: '', label: 'ทั้งหมด' },
  { value: 'draft', label: 'แบบร่าง' },
  { value: 'generating', label: 'กำลังสร้าง' },
  { value: 'completed', label: 'เสร็จแล้ว' },
  { value: 'failed', label: 'ล้มเหลว' },
];

function formatUpdatedAt(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString('th-TH', {
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function ProjectsScreen() {
  const [projects, setProjects] = useState<ProjectSummary[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [statusFilter, setStatusFilter] = useState('');
  const [query, setQuery] = useState('');
  const abortRef = useRef<AbortController | null>(null);

  const load = useCallback(async (status: string, q: string) => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setError(null);
    try {
      setProjects(
        await listProjects(
          { status: status || undefined, q: q.trim() || undefined },
          controller.signal,
        ),
      );
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') return;
      setError(
        e instanceof ApiException ? e.message : 'โหลดรายการโปรเจกต์ไม่สำเร็จ',
      );
    }
  }, []);

  useEffect(() => {
    void load(statusFilter, query);
    return () => abortRef.current?.abort();
  }, [load, statusFilter, query]);

  return (
    <>
      <div className="app-bar">
        <h1>โปรเจกต์ของฉัน</h1>
      </div>
      <div className="app-content">
        <div className="row" style={{ gap: 8, flexWrap: 'wrap', marginBottom: 12 }}>
          <input
            className="text-field"
            style={{ flex: 1, minWidth: 200 }}
            placeholder="ค้นหาชื่อสินค้า..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label="ค้นหาโปรเจกต์"
          />
        </div>
        <div className="chip-row" style={{ marginBottom: 16 }}>
          {STATUS_FILTERS.map((filter) => (
            <button
              key={filter.value}
              type="button"
              className={`chip${statusFilter === filter.value ? ' selected' : ''}`}
              onClick={() => setStatusFilter(filter.value)}
            >
              {filter.label}
            </button>
          ))}
        </div>

        {projects === null && !error && <LoadingState label="กำลังโหลดโปรเจกต์..." />}
        {error && (
          <ErrorState
            title="โหลดโปรเจกต์ไม่สำเร็จ"
            description={error}
            onRetry={() => void load(statusFilter, query)}
          />
        )}
        {projects !== null && !error && projects.length === 0 && (
          <EmptyState
            title="ยังไม่มีโปรเจกต์"
            description="เริ่มจากการซิงก์สินค้าจาก Shopee ในหน้า “สร้าง”"
            action={
              <Link to="/create" className="ui-btn ui-btn--primary ui-btn--md">
                สร้างวิดีโอแรกของคุณ
              </Link>
            }
          />
        )}
        {projects !== null && !error && projects.length > 0 && (
          <div className="projects-grid">
            {projects.map((project) => {
              const action = projectActionTarget(project);
              return (
                <div className="card" key={project.id}>
                  <div className="row" style={{ gap: 12, alignItems: 'flex-start' }}>
                    {project.thumbnailUrl ? (
                      <img
                        src={project.thumbnailUrl}
                        alt={`รูปสินค้า ${project.productTitle}`}
                        loading="lazy"
                        style={{
                          width: 64,
                          height: 64,
                          objectFit: 'cover',
                          borderRadius: 'var(--radius-sm)',
                          border: '1px solid var(--color-border)',
                        }}
                      />
                    ) : null}
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div className="row between" style={{ gap: 8 }}>
                        <strong style={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>
                          {project.productTitle}
                        </strong>
                        <Badge tone={projectStatusTone(project.status)}>
                          {projectStatusLabel(project.status)}
                        </Badge>
                      </div>
                      <div className="muted small" style={{ marginTop: 4 }}>
                        อัปเดตล่าสุด <span className="tabular-nums">{formatUpdatedAt(project.updatedAt)}</span>
                      </div>
                      <div style={{ marginTop: 10 }}>
                        <Link to={action.to} className="btn btn-outline" style={{ display: 'inline-flex' }}>
                          {action.label}
                        </Link>
                      </div>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </>
  );
}
