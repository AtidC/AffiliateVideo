import { useRef } from 'react';
import { Icon } from '../../../shared/ui';
import {
  formatSecondsMMSS,
  type VideoReferenceItem,
} from '../../prompt_studio/videoPromptPlan';
import {
  MAX_PRODUCT_IMAGES,
  MAX_REFERENCE_VIDEOS,
  canSelectMoreProductImages,
  hasDisallowedTitleChars,
  sanitizeShopeeTitle,
} from '../createProjectRules';
import type { ShopeeProduct } from '../shopeeClientExtractor';

interface ShopeeSyncCardProps {
  product: ShopeeProduct | null;
  productTitle: string;
  titleAutoCleaned: boolean;
  onTitleChange: (nextTitle: string) => void;
  extracting: boolean;
  error: string | null;
  selectedIndexes: Set<number>;
  onToggleImage: (index: number) => void;
  onOpenLightbox: (index: number) => void;
  videoReferences: VideoReferenceItem[];
  onToggleVideo: (url: string) => void;
  onOpenVideoPreview: (url: string) => void;
  onFilesSelected: (files: File[]) => void;
}

export function ShopeeSyncCard({
  product,
  productTitle,
  onTitleChange,
  extracting,
  error,
  selectedIndexes,
  onToggleImage,
  onOpenLightbox,
  videoReferences,
  onToggleVideo,
  onOpenVideoPreview,
  onFilesSelected,
}: ShopeeSyncCardProps) {
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  if (product === null) {
    return (
      <section className="m-sync-card m-sync-card--wait" aria-label="ซิงก์สินค้าจาก Shopee">
        <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <span className="sync-waiting__dot-wrap" aria-hidden="true">
            <span className="sync-waiting__dot-ping" />
            <span className="sync-waiting__dot" />
          </span>
          <strong style={{ fontSize: 14 }}>
            {extracting ? 'กำลังดึงข้อมูลจาก Shopee...' : 'รอหน้าสินค้าจาก Shopee'}
          </strong>
        </div>
        <p className="m-hint" style={{ margin: 0 }}>
          เปิดหน้าสินค้า <code>shopee.co.th</code> แล้วสลับกลับมา
        </p>
        {error && (
          <div style={{ color: '#ff4d4f', fontSize: 12 }} role="alert">
            {error}
          </div>
        )}
      </section>
    );
  }

  const selectedCount = selectedIndexes.size;
  const quotaFull = !canSelectMoreProductImages(selectedCount);
  const shopeeVideos = product.videos ?? [];
  const videoQuotaFull = videoReferences.length >= MAX_REFERENCE_VIDEOS;
  const titleHasDisallowed = hasDisallowedTitleChars(productTitle);
  const titleEmpty = productTitle.trim().length === 0;
  const thumb = product.images[0] ?? '';

  function handleFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    onFilesSelected(Array.from(files));
    if (fileInputRef.current) fileInputRef.current.value = '';
  }

  return (
    <>
      <div className="m-sync-card">
        {thumb ? (
          <img className="m-sync-thumb" src={thumb} alt="" aria-hidden="true" />
        ) : (
          <div className="m-sync-thumb">Shopee</div>
        )}
        <div style={{ flex: 1, minWidth: 0 }}>
          <textarea
            rows={3}
            className={`m-field-input${titleHasDisallowed || titleEmpty ? ' invalid' : ''}`}
            style={{ resize: 'none', lineHeight: 1.4, display: 'block' }}
            value={productTitle}
            onChange={(e) => onTitleChange(e.target.value)}
            placeholder="ชื่อสินค้า (ไทย/อังกฤษ)"
            aria-label="ชื่อสินค้า"
          />
          {titleHasDisallowed && (
            <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginTop: 4, fontSize: 11, color: '#ff4d4f' }}>
              <span>พบอักขระที่ไม่รองรับ</span>
              <button
                type="button"
                style={{ color: '#ffc400', background: 'none', border: 'none', fontWeight: 700, cursor: 'pointer', padding: 0 }}
                onClick={() => onTitleChange(sanitizeShopeeTitle(productTitle))}
              >
                ล้างอัตโนมัติ
              </button>
            </div>
          )}
        </div>
      </div>

      <div className="m-section-head">
        เลือกรูป ที่ต้องการที่ต้องการให้ปรากฏใน VDO
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <span>{selectedCount} / {MAX_PRODUCT_IMAGES}</span>
          <input
            ref={fileInputRef}
            type="file"
            accept="image/jpeg,image/png,image/webp"
            multiple
            hidden
            onChange={(e) => handleFiles(e.target.files)}
          />
          <button
            type="button"
            className="m-pill-btn"
            style={{ height: 26, fontSize: 11, padding: '0 10px' }}
            disabled={quotaFull}
            onClick={() => fileInputRef.current?.click()}
          >
            + เพิ่มรูป
          </button>
        </div>
      </div>

      <div className="m-pick-grid m-pick-grid--images">
        {product.images.map((image, index) => {
          const selected = selectedIndexes.has(index);
          return (
            <div
              key={`${image}-${index}`}
              className={`m-pick-tile${selected ? ' selected' : ''}`}
              role="button"
              tabIndex={0}
              aria-pressed={selected}
              aria-label={selected ? `ยกเลิกเลือกรูปที่ ${index + 1}` : `เลือกรูปที่ ${index + 1}`}
              onClick={() => onToggleImage(index)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  onToggleImage(index);
                }
              }}
            >
              <img src={image} alt={`รูปสินค้า ${index + 1}`} loading="lazy" />
              <span className="m-pick-num">{selected ? '✓' : ''}</span>
              <button
                type="button"
                className="m-pick-zoom"
                aria-label={`ขยายรูป ${index + 1}`}
                onClick={(e) => {
                  e.stopPropagation();
                  onOpenLightbox(index);
                }}
              >
                <Icon name="eye" size={11} />
              </button>
            </div>
          );
        })}
      </div>

      {shopeeVideos.length > 0 && (
        <>
          <div className="m-section-head">
            เลือก vdo เพื่อให้ตัวละครเคลื่อนไหวตาม<span>{videoReferences.length} / {MAX_REFERENCE_VIDEOS}</span>
          </div>
          <div className="m-pick-grid m-pick-grid--videos">
            {shopeeVideos.map((videoUrl, index) => {
              const refItem = videoReferences.find((v) => v.url === videoUrl);
              const selected = Boolean(refItem);
              const hasRange = refItem && refItem.endSec > refItem.startSec;
              return (
                <div
                  key={`vid-${videoUrl}-${index}`}
                  className={`m-pick-tile${selected ? ' selected' : ''}`}
                  role="button"
                  tabIndex={0}
                  aria-pressed={selected}
                  aria-label={`เปิดวิดีโอที่ ${index + 1} เพื่อเลือกช่วง Motion Reference`}
                  onClick={() => onOpenVideoPreview(videoUrl)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      onOpenVideoPreview(videoUrl);
                    }
                  }}
                >
                  <video src={videoUrl} muted playsInline preload="metadata" />
                  <button
                    type="button"
                    className="m-pick-num"
                    aria-label={selected ? 'ยกเลิกเลือกวิดีโอนี้' : 'เลือกช่วง Motion Reference'}
                    style={{ border: selected ? '1.5px solid #ffc400' : '1.5px solid rgba(255,255,255,0.8)', padding: 0, cursor: 'pointer' }}
                    onClick={(e) => {
                      e.stopPropagation();
                      if (selected) {
                        onToggleVideo(videoUrl);
                      } else if (!videoQuotaFull) {
                        onOpenVideoPreview(videoUrl);
                      }
                    }}
                  >
                    {selected ? '✓' : ''}
                  </button>
                  <span className={`m-pick-badge${hasRange ? ' range' : ''}`}>
                    <Icon name="play" size={10} />
                    <span>
                      {hasRange
                        ? `${formatSecondsMMSS(refItem.startSec)}–${formatSecondsMMSS(refItem.endSec)}`
                        : 'วิดีโอ'}
                    </span>
                  </span>
                </div>
              );
            })}
          </div>
        </>
      )}

      {error && (
        <p style={{ color: '#ff4d4f', fontSize: 12, marginTop: 8 }} role="alert">
          {error}
        </p>
      )}
    </>
  );
}
