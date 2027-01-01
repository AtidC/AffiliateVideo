import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { EmptyState, ErrorState, Icon, LoadingState } from '../../shared/ui';
import { formatVideoExpiry } from './videoExpiry';
import {
  listVideos,
  type DraftProjectItem,
  type VideoTakeItem,
} from './videosRepository';

type ViewTab = 'videos' | 'drafts';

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

export function VideosScreen() {
  const [searchParams, setSearchParams] = useSearchParams();
  const tab: ViewTab = searchParams.get('tab') === 'drafts' ? 'drafts' : 'videos';
  const setTab = (next: ViewTab) => {
    setSearchParams(next === 'drafts' ? { tab: 'drafts' } : {}, { replace: true });
  };
  const [videos, setVideos] = useState<VideoTakeItem[] | null>(null);
  const [drafts, setDrafts] = useState<DraftProjectItem[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const abortRef = useRef<AbortController | null>(null);

  const load = useCallback(async (q: string) => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setError(null);
    try {
      const res = await listVideos(q, controller.signal);
      setVideos(res.videos);
      setDrafts(res.drafts);
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') return;
      setError(
        e instanceof ApiException ? e.message : 'โหลดรายการวิดีโอไม่สำเร็จ',
      );
    }
  }, []);

  useEffect(() => {
    void load(query);
    return () => abortRef.current?.abort();
  }, [load, query]);

  return (
    <div className="app-content">
      <div className="row" style={{ gap: 8, flexWrap: 'wrap', marginBottom: 12 }}>
        <input
          className="text-field"
          style={{ flex: 1, minWidth: 200 }}
          placeholder="ค้นหาชื่อสินค้า..."
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          aria-label="ค้นหาวิดีโอ"
        />
      </div>

      <div className="chip-row" style={{ marginBottom: 16 }}>
        <button
          type="button"
          className={`chip${tab === 'videos' ? ' selected' : ''}`}
          onClick={() => setTab('videos')}
        >
          วิดีโอทั้งหมด ({videos?.length ?? 0})
        </button>
        <button
          type="button"
          className={`chip${tab === 'drafts' ? ' selected' : ''}`}
          onClick={() => setTab('drafts')}
        >
          แบบร่าง ({drafts.length})
        </button>
      </div>

      {videos === null && !error && <LoadingState label="กำลังโหลดวิดีโอ..." />}
      {error && (
        <ErrorState
          title="โหลดวิดีโอไม่สำเร็จ"
          description={error}
          onRetry={() => void load(query)}
        />
      )}

      {videos !== null && !error && tab === 'videos' && (
        videos.length === 0 ? (
          <EmptyState
            title="ยังไม่มีวิดีโอที่สร้าง"
            description="เริ่มสร้างวิดีโอแรกของคุณจากหน้าสร้างวิดีโอ หรือเช็กงานที่ค้างอยู่ในแท็บแบบร่าง"
            action={
              <Link to="/create" className="ui-btn ui-btn--primary ui-btn--md">
                สร้างวิดีโอแรกของคุณ
              </Link>
            }
          />
        ) : (
          <div className="videos-grid">
            {videos.map((item) => {
              const expiry = formatVideoExpiry(item.expiresAt);
              const promptUrl = `/projects/${encodeURIComponent(item.projectId)}/prompt`;
              const resultUrl = `/projects/${encodeURIComponent(item.projectId)}/result`;
              const runUrl = `/projects/${encodeURIComponent(item.projectId)}/runs/${encodeURIComponent(item.id)}`;
              const isActive =
                item.status === 'processing' ||
                item.status === 'submitted' ||
                item.status === 'queued';
              const canDownload = Boolean(item.videoUrl) && !item.expired && !expiry?.expired;

              return (
                <article className="video-card" key={item.id}>
                  <div className="video-card__media">
                    {canDownload ? (
                      <video
                        controls
                        playsInline
                        preload="metadata"
                        poster={item.thumbnailUrl || undefined}
                        src={item.videoUrl}
                        aria-label={`วิดีโอ ${item.projectTitle} Take ${item.takeNumber}`}
                      />
                    ) : (
                      <Link
                        to={isActive ? runUrl : resultUrl}
                        state={{ run: item.runView }}
                        className="video-card__placeholder"
                      >
                        {item.thumbnailUrl && (
                          <img
                            src={item.thumbnailUrl}
                            alt={item.projectTitle}
                            loading="lazy"
                          />
                        )}
                        <span className="video-card__placeholder-label">
                          {item.expired || expiry?.expired
                            ? 'วิดีโอหมดอายุแล้ว'
                            : isActive
                              ? 'กำลังสร้างวิดีโอ...'
                              : 'ยังไม่มีไฟล์วิดีโอ'}
                        </span>
                      </Link>
                    )}

                    <div className="video-card__top-bar">
                      <div className="video-card__actions">
                        {canDownload && (
                          <a
                            href={item.videoUrl}
                            download
                            className="video-card__icon-btn"
                            title="ดาวน์โหลดวิดีโอ (.mp4)"
                            aria-label={`ดาวน์โหลด ${item.projectTitle} Take ${item.takeNumber}`}
                          >
                            <Icon name="download" size={16} />
                          </a>
                        )}
                        <Link
                          to={promptUrl}
                          state={{ from: '/videos' }}
                          className="video-card__icon-btn"
                          title="แก้ไข Prompt / รูปสินค้า"
                          aria-label={`แก้ไข ${item.projectTitle}`}
                        >
                          <Icon name="edit" size={16} />
                        </Link>
                      </div>
                    </div>
                  </div>

                  <div className="video-card__body">
                    <Link
                      to={isActive ? runUrl : resultUrl}
                      state={{ run: item.runView }}
                      className="video-card__title"
                      title={item.projectTitle}
                    >
                      {item.projectTitle || item.projectId}
                    </Link>
                    <div className="video-card__meta tabular-nums">
                      {item.planRevision > 0 ? `Prompt Rev ${item.planRevision}` : '—'}
                      {item.resolution ? ` · ${item.resolution}` : ''}
                      {item.durationSeconds > 0 ? ` · ${item.durationSeconds} วิ` : ''}
                    </div>
                    {expiry && (
                      <div
                        className={`video-card__expiry${expiry.expired ? ' video-card__expiry--expired' : expiry.urgent ? ' video-card__expiry--urgent' : ''}`}
                      >
                        <Icon name="clock" size={13} />
                        <span>{expiry.label}</span>
                      </div>
                    )}
                  </div>
                </article>
              );
            })}
          </div>
        )
      )}

      {videos !== null && !error && tab === 'drafts' && (
        drafts.length === 0 ? (
          <EmptyState
            title="ไม่มีงานแบบร่าง"
            description="งานที่สร้าง Video Prompt ไว้แต่ยังไม่ได้สั่งสร้างวิดีโอจะแสดงที่นี่"
          />
        ) : (
          <div className="videos-grid">
            {drafts.map((draft) => {
              const editUrl = `/projects/${encodeURIComponent(draft.id)}/prompt`;
              const title = draft.productTitle || draft.id;
              return (
                <article className="video-card" key={draft.id}>
                  <div className="video-card__media">
                    <Link
                      to={editUrl}
                      state={{ from: '/videos?tab=drafts' }}
                      className="video-card__placeholder"
                    >
                      {draft.thumbnailUrl && (
                        <img
                          src={draft.thumbnailUrl}
                          alt={title}
                          loading="lazy"
                        />
                      )}
                      <span className="video-card__placeholder-label">
                        เปิดแก้ไข Prompt
                      </span>
                    </Link>

                    <div className="video-card__top-bar">
                      <div className="video-card__actions">
                        <Link
                          to={editUrl}
                          state={{ from: '/videos?tab=drafts' }}
                          className="video-card__icon-btn"
                          title="แก้ไข Prompt / รูปสินค้า"
                          aria-label={`แก้ไข ${title}`}
                        >
                          <Icon name="edit" size={16} />
                        </Link>
                      </div>
                    </div>
                  </div>

                  <div className="video-card__body">
                    <Link
                      to={editUrl}
                      state={{ from: '/videos?tab=drafts' }}
                      className="video-card__title"
                      title={title}
                    >
                      {title}
                    </Link>
                    <div className="video-card__meta tabular-nums">
                      อัปเดต {formatUpdatedAt(draft.updatedAt)}
                    </div>
                  </div>
                </article>
              );
            })}
          </div>
        )
      )}
    </div>
  );
}