import { useCallback, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { ApiException } from '../../core/api/client';
import { EmptyState, ErrorState, Icon, LoadingState } from '../../shared/ui';
import { listCharacters, type CharacterAssetView } from '../characters/charactersRepository';
import { formatVideoExpiry } from './videoExpiry';
import {
  listVideos,
  type DraftProjectItem,
  type VideoItem,
} from './videosRepository';

type ViewTab = 'videos' | 'drafts' | 'chars';

function fmtDur(sec: number): string {
  const s = Math.max(0, Math.round(sec));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

export function VideosScreen() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const rawTab = searchParams.get('tab');
  const tab: ViewTab = rawTab === 'drafts' ? 'drafts' : rawTab === 'chars' ? 'chars' : 'videos';
  const setTab = (next: ViewTab) => {
    setSearchParams(next === 'videos' ? {} : { tab: next }, { replace: true });
  };
  const [videos, setVideos] = useState<VideoItem[] | null>(null);
  const [drafts, setDrafts] = useState<DraftProjectItem[]>([]);
  const [chars, setChars] = useState<CharacterAssetView[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selectMode, setSelectMode] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [detailItem, setDetailItem] = useState<VideoItem | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  function toggleSelect(id: string) {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      if (next.size > 0) setSelectMode(true);
      return next;
    });
  }

  function openInEditor(items: VideoItem[]) {
    const usable = items.filter((v) => Boolean(v.videoUrl) && !v.expired);
    if (usable.length === 0) return;
    navigate('/editor', {
      state: {
        initialVideos: usable.map((v) => ({
          id: v.id,
          url: v.videoUrl,
          label: v.projectTitle || v.projectId,
          durationSeconds: v.durationSeconds > 0 ? v.durationSeconds : 15,
          thumbnailUrl: v.thumbnailUrl,
        })),
      },
    });
  }

  const load = useCallback(async () => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setError(null);
    try {
      const res = await listVideos('', controller.signal);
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
    void load();
    return () => abortRef.current?.abort();
  }, [load]);

  useEffect(() => {
    if (tab !== 'chars' || chars !== null) return;
    const controller = new AbortController();
    void listCharacters(controller.signal)
      .then((res) => setChars(res))
      .catch(() => setChars([]));
    return () => controller.abort();
  }, [tab, chars]);

  const showSelectBar = tab === 'videos' && (selectMode || selectedIds.size > 0);

  return (
    <div className="m-screen">
      <header className="m-topbar">
        <h1 className="m-topbar-title">คลัง</h1>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
          {tab === 'videos' && (
            <button
              type="button"
              className="m-pill-btn"
              onClick={() => {
                setSelectMode((prev) => {
                  if (prev) setSelectedIds(new Set());
                  return !prev;
                });
              }}
            >
              {selectMode ? 'เสร็จสิ้น' : 'เลือก'}
            </button>
          )}
          <Link to="/create" className="m-icon-btn" aria-label="สร้างวิดีโอใหม่">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2">
              <path d="M12 5v14M5 12h14" />
            </svg>
          </Link>
        </div>
      </header>

      <div className="m-seg" role="tablist" aria-label="หมวดคลัง">
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'videos'}
          className={tab === 'videos' ? 'active' : ''}
          onClick={() => setTab('videos')}
        >
          วิดีโอ
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'drafts'}
          className={tab === 'drafts' ? 'active' : ''}
          onClick={() => setTab('drafts')}
        >
          แบบร่าง
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'chars'}
          className={tab === 'chars' ? 'active' : ''}
          onClick={() => setTab('chars')}
        >
          ตัวละคร
        </button>
      </div>

      <div className={`m-scroll ${showSelectBar ? 'm-scroll--with-bar' : 'm-scroll--with-nav'}`}>
        {tab === 'videos' && (
          <p className="m-hint">แตะหลายรายการแล้วกด “ตัดต่อ” เพื่อวางลง Timeline ทันที</p>
        )}

        {videos === null && !error && tab !== 'chars' && (
          <LoadingState label="กำลังโหลดคลัง..." />
        )}
        {error && tab !== 'chars' && (
          <ErrorState
            title="โหลดวิดีโอไม่สำเร็จ"
            description={error}
            onRetry={() => void load()}
          />
        )}

        {videos !== null && !error && tab === 'videos' && (
          videos.length === 0 ? (
            <EmptyState
              title="ยังไม่มีวิดีโอ"
              description="กดปุ่ม + ด้านบนเพื่อสร้างวิดีโอแรกของคุณ"
              action={
                <Link to="/create" className="m-pill-btn primary">
                  สร้างวิดีโอแรก
                </Link>
              }
            />
          ) : (
            <div className="m-lib-grid">
              {videos.map((item) => {
                const expiry = formatVideoExpiry(item.expiresAt);
                const canPlay = Boolean(item.videoUrl) && !item.expired && !expiry?.expired;
                const isSelected = selectedIds.has(item.id);
                const isActive =
                  item.status === 'processing' ||
                  item.status === 'submitted' ||
                  item.status === 'queued';
                const runUrl = `/projects/${encodeURIComponent(item.projectId)}/runs/${encodeURIComponent(item.id)}`;
                return (
                  <div
                    key={item.id}
                    className={`m-lib-tile${isSelected ? ' selected' : ''}`}
                    role="button"
                    tabIndex={0}
                    onClick={() => {
                      if (selectMode) {
                        if (canPlay) toggleSelect(item.id);
                        return;
                      }
                      if (isActive) {
                        navigate(runUrl, { state: { run: item.runView } });
                        return;
                      }
                      setDetailItem(item);
                    }}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault();
                        if (selectMode && canPlay) toggleSelect(item.id);
                        else setDetailItem(item);
                      }
                    }}
                  >
                    {item.thumbnailUrl ? (
                      <img
                        className="m-lib-tile__img"
                        src={item.thumbnailUrl}
                        alt={item.projectTitle}
                        loading="lazy"
                      />
                    ) : (
                      <div
                        className="m-lib-tile__img"
                        style={{ background: 'linear-gradient(155deg,#2c5364,#0f2027)' }}
                      />
                    )}
                    <span className="m-lib-tile__scrim" aria-hidden="true" />
                    <span className="m-lib-tile__src ai">
                      {isActive ? 'กำลังสร้าง' : expiry?.expired ? 'หมดอายุ' : 'AI'}
                    </span>
                    {canPlay && (
                      <button
                        type="button"
                        className="m-lib-tile__check"
                        aria-label={`เลือก ${item.projectTitle}`}
                        aria-pressed={isSelected}
                        onClick={(e) => {
                          e.stopPropagation();
                          toggleSelect(item.id);
                        }}
                      >
                        {isSelected ? '✓' : ''}
                      </button>
                    )}
                    {item.durationSeconds > 0 && (
                      <span className="m-lib-tile__dur">{fmtDur(item.durationSeconds)}</span>
                    )}
                    <span className="m-lib-tile__title">
                      {item.projectTitle || item.projectId}
                    </span>
                  </div>
                );
              })}
            </div>
          )
        )}

        {videos !== null && !error && tab === 'drafts' && (
          drafts.length === 0 ? (
            <EmptyState
              title="ไม่มีแบบร่าง"
              description="งานที่สร้าง Storyboard ค้างไว้จะแสดงที่นี่"
            />
          ) : (
            <div className="m-lib-grid">
              {drafts.map((draft) => {
                const editUrl = `/projects/${encodeURIComponent(draft.id)}/prompt`;
                const title = draft.productTitle || draft.id;
                return (
                  <Link
                    key={draft.id}
                    to={editUrl}
                    state={{ from: '/videos?tab=drafts' }}
                    className="m-lib-tile"
                    style={{ textDecoration: 'none' }}
                  >
                    {draft.thumbnailUrl ? (
                      <img
                        className="m-lib-tile__img"
                        src={draft.thumbnailUrl}
                        alt={title}
                        loading="lazy"
                      />
                    ) : (
                      <div
                        className="m-lib-tile__img"
                        style={{ background: 'linear-gradient(155deg,#333,#18181b)' }}
                      />
                    )}
                    <span className="m-lib-tile__scrim" aria-hidden="true" />
                    <span className="m-lib-tile__src">แบบร่าง</span>
                    <span className="m-lib-tile__title">{title}</span>
                  </Link>
                );
              })}
            </div>
          )
        )}

        {tab === 'chars' && (
          chars === null ? (
            <LoadingState label="กำลังโหลดตัวละคร..." />
          ) : chars.length === 0 ? (
            <EmptyState
              title="ยังไม่มีตัวละคร"
              description="เพิ่มตัวละครของคุณเพื่อใช้ซ้ำได้ทุกคลิป"
              action={
                <Link to="/characters" className="m-pill-btn primary">
                  + เพิ่มตัวละคร
                </Link>
              }
            />
          ) : (
            <div className="m-lib-grid">
              {chars.map((c) => (
                <Link
                  key={c.id}
                  to="/characters"
                  className="m-lib-tile"
                  style={{ textDecoration: 'none' }}
                >
                  <img className="m-lib-tile__img" src={c.sourceUri} alt={c.name} loading="lazy" />
                  <span className="m-lib-tile__scrim" aria-hidden="true" />
                  {c.voiceAudioUri && <span className="m-lib-tile__src ai">มีเสียง</span>}
                  <span className="m-lib-tile__title">{c.name}</span>
                </Link>
              ))}
            </div>
          )
        )}
      </div>

      {showSelectBar && (
        <div className="m-lib-bar" role="status">
          <span style={{ fontWeight: 700, fontSize: 13 }}>
            เลือก {selectedIds.size} รายการ
          </span>
          <button
            type="button"
            className="m-pill-btn primary"
            disabled={selectedIds.size === 0}
            onClick={() =>
              openInEditor((videos ?? []).filter((v) => selectedIds.has(v.id)))
            }
          >
            ตัดต่อ ({selectedIds.size})
          </button>
        </div>
      )}

      {detailItem && (
        <div
          className="m-sheet-backdrop"
          onClick={(e) => {
            if (e.target === e.currentTarget) setDetailItem(null);
          }}
        >
          <div className="m-sheet">
            <div className="m-sheet__grab" />
            <div className="m-sheet__head">
              <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                {detailItem.projectTitle || detailItem.projectId}
              </span>
              <button
                type="button"
                className="m-icon-btn plain"
                aria-label="ปิด"
                onClick={() => setDetailItem(null)}
              >
                <Icon name="x" size={18} />
              </button>
            </div>
            <div className="m-sheet__body">
              {detailItem.videoUrl && !detailItem.expired ? (
                <video
                  controls
                  playsInline
                  poster={detailItem.thumbnailUrl || undefined}
                  src={detailItem.videoUrl}
                  style={{
                    width: '100%',
                    maxHeight: '42dvh',
                    borderRadius: 12,
                    background: '#000',
                    objectFit: 'contain',
                  }}
                />
              ) : (
                <div className="m-hint" style={{ textAlign: 'center', padding: 24 }}>
                  วิดีโอหมดอายุหรือยังไม่มีไฟล์
                </div>
              )}
              {detailItem.expiresAt && (
                <div className="m-hint" style={{ margin: 0 }}>
                  {formatVideoExpiry(detailItem.expiresAt)?.label}
                </div>
              )}
              {detailItem.videoUrl && !detailItem.expired && (
                <button
                  type="button"
                  className="m-cta-lg"
                  onClick={() => {
                    const target = detailItem;
                    setDetailItem(null);
                    openInEditor([target]);
                  }}
                >
                  <Icon name="scissors" size={16} />
                  ตัดต่อใน Editor
                </button>
              )}
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
                {detailItem.videoUrl && !detailItem.expired && (
                  <a
                    href={detailItem.videoUrl}
                    download
                    className="m-pill-btn"
                    style={{ height: 42 }}
                  >
                    <Icon name="download" size={15} />
                    Download
                  </a>
                )}
                <Link
                  to={`/projects/${encodeURIComponent(detailItem.projectId)}/prompt`}
                  state={{ from: '/videos' }}
                  className="m-pill-btn"
                  style={{ height: 42 }}
                >
                  <Icon name="edit" size={15} />
                  แก้ Prompt
                </Link>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
