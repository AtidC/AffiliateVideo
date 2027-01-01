import { useRef } from 'react';
import { Icon } from '../../../shared/ui';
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
  selectedVideoUrls: Set<string>;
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
  selectedVideoUrls,
  onToggleVideo,
  onOpenVideoPreview,
  onFilesSelected,
}: ShopeeSyncCardProps) {
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  if (product === null) {
    return (
      <section className="ui-card sync-card" aria-label="ซิงก์สินค้าจาก Shopee">
        <div className="sync-waiting__header">
          <div className="sync-waiting__title-group">
            <span className="sync-waiting__dot-wrap" aria-hidden="true">
              <span className="sync-waiting__dot-ping" />
              <span className="sync-waiting__dot" />
            </span>
            <div>
              <h2 className="sync-waiting__title">
                {extracting
                  ? 'กำลังดึงข้อมูลสินค้าจาก Shopee...'
                  : 'กำลังรอตรวจจับหน้าสินค้าจาก Shopee...'}
              </h2>
              <p className="sync-waiting__subtitle">
                ไม่ต้องก๊อปปี้หรือวางลิงก์ — แอปจะดึงข้อมูลเข้ามาให้อัตโนมัติ
              </p>
            </div>
          </div>
          <span className="sync-waiting__badge">รอสินค้า</span>
        </div>

        <div className="sync-waiting__steps">
          <div className="sync-waiting__step">
            <span className="sync-waiting__step-num">1</span>
            <div>
              <div className="sync-waiting__step-title">เปิดหน้าสินค้าบน Shopee</div>
              <div className="sync-waiting__step-desc">
                เปิดหน้าสินค้าที่ต้องการทำคลิปค้างไว้ในแท็บหรือแอป Shopee
              </div>
            </div>
          </div>
          <div className="sync-waiting__step">
            <span className="sync-waiting__step-num">2</span>
            <div>
              <div className="sync-waiting__step-title">สลับกลับมาที่ AffiliateVideo</div>
              <div className="sync-waiting__step-desc">
                แอปจะดึงชื่อและรูปสินค้าเข้ามาให้อัตโนมัติทันที
              </div>
            </div>
          </div>
        </div>

        <p className="sync-waiting__domain-note">
          รองรับเฉพาะหน้าสินค้า <code>shopee.co.th</code> / <code>s.shopee.co.th</code>
        </p>

        {error && (
          <div className="cropper-error" role="alert">
            {error}
          </div>
        )}
      </section>
    );
  }

  const selectedCount = selectedIndexes.size;
  const quotaFull = !canSelectMoreProductImages(selectedCount);
  const shopeeVideos = product.videos ?? [];
  const videoQuotaFull = selectedVideoUrls.size >= MAX_REFERENCE_VIDEOS;

  function handleFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    onFilesSelected(Array.from(files));
    if (fileInputRef.current) fileInputRef.current.value = '';
  }

  return (
    <section className="ui-card sync-card" aria-label="ซิงก์สินค้าจาก Shopee">
      <div className="sync-product-box">
        <div className="sync-title-field">
          <div className="sync-title-label-row">
            <label className="sync-title-label" htmlFor="shopee-product-title">
              ชื่อสินค้า
            </label>
            <span className="sync-title-warn-tag">
              (ควรลบคำโฆษณา/ชื่อร้านออกให้เหลือแค่ ชื่อสินค้า)
            </span>
          </div>
          {(() => {
            const titleHasDisallowed = hasDisallowedTitleChars(productTitle);
            const titleEmpty = productTitle.trim().length === 0;
            return (
              <>
                <input
                  id="shopee-product-title"
                  type="text"
                  className={`sync-title-input${titleHasDisallowed || titleEmpty ? ' sync-title-input--invalid' : ''}`}
                  value={productTitle}
                  onChange={(e) => onTitleChange(e.target.value)}
                  placeholder="ระบุชื่อสินค้า (ภาษาไทย/อังกฤษ)"
                  aria-label="ชื่อสินค้า"
                  aria-invalid={titleHasDisallowed || titleEmpty}
                />
                {titleHasDisallowed ? (
                  <div className="sync-title-feedback sync-title-feedback--danger" role="alert">
                    <span>ยังมี Emoji หรือภาษาอื่น กรุณาแก้ไขให้เหลือแค่ชื่อสินค้า (ไทย/อังกฤษ)</span>
                    <button
                      type="button"
                      className="sync-title-clean-btn"
                      onClick={() => onTitleChange(sanitizeShopeeTitle(productTitle))}
                    >
                      ล้างอัตโนมัติ
                    </button>
                  </div>
                ) : titleEmpty ? (
                  <p className="sync-title-feedback sync-title-feedback--danger" role="alert">
                    กรุณาระบุชื่อสินค้า
                  </p>
                ) : null}
              </>
            );
          })()}
        </div>

        <div className="sync-toolbar">
          <div
            className={`sync-counter${selectedCount === 0 ? ' sync-counter--empty' : ''}`}
            aria-live="polite"
          >
            เลือกรูปสินค้าอ้างอิง (เลือกแล้ว {selectedCount} / {MAX_PRODUCT_IMAGES} รูป ·
            บังคับอย่างน้อย 1 รูป
            {shopeeVideos.length > 0
              ? ` · วิดีโออ้างอิง ${selectedVideoUrls.size} / ${MAX_REFERENCE_VIDEOS} คลิป`
              : ''}
            )
          </div>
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
            className="sync-add-btn"
            disabled={quotaFull}
            onClick={() => fileInputRef.current?.click()}
          >
            <Icon name="upload" size={14} />
            <span>เพิ่มรูปจากเครื่อง</span>
          </button>
        </div>

        <div className="sync-grid">
          {shopeeVideos.map((videoUrl, index) => {
            const selected = selectedVideoUrls.has(videoUrl);
            return (
              <div
                key={`video-${videoUrl}-${index}`}
                className={`sync-tile${selected ? ' selected' : ''}`}
              >
                <button
                  type="button"
                  className="sync-tile__image"
                  aria-label={`ดูวิดีโอสินค้า ${index + 1}`}
                  onClick={() => onOpenVideoPreview(videoUrl)}
                >
                  <video
                    src={videoUrl}
                    muted
                    playsInline
                    preload="metadata"
                  />
                </button>
                <span className="sync-tile__video-badge" aria-hidden="true">
                  <Icon name="play" size={11} />
                  <span>วิดีโอ</span>
                </span>
                <button
                  type="button"
                  className={`sync-tile__select${selected ? ' selected' : ''}`}
                  aria-label={selected ? 'ยกเลิกเลือกวิดีโอนี้' : 'เลือกวิดีโอนี้เป็นวิดีโออ้างอิง'}
                  disabled={!selected && videoQuotaFull}
                  onClick={(e) => {
                    e.stopPropagation();
                    onToggleVideo(videoUrl);
                  }}
                >
                  {selected ? (
                    <Icon name="check" size={14} />
                  ) : (
                    <span aria-hidden="true">+</span>
                  )}
                </button>
              </div>
            );
          })}
          {product.images.map((image, index) => {
            const selected = selectedIndexes.has(index);
            return (
              <div
                key={`${image}-${index}`}
                className={`sync-tile${selected ? ' selected' : ''}`}
              >
                <button
                  type="button"
                  className="sync-tile__image"
                  aria-label={`ดูรูปสินค้า ${index + 1} เต็มจอ`}
                  onClick={() => onOpenLightbox(index)}
                >
                  <img src={image} alt={`รูปสินค้า ${index + 1}`} loading="lazy" />
                </button>
                {image.startsWith('blob:') && (
                  <span className="sync-tile__pending">รออัปโหลด</span>
                )}
                <button
                  type="button"
                  className={`sync-tile__select${selected ? ' selected' : ''}`}
                  aria-label={selected ? 'ยกเลิกเลือกรูปนี้' : 'เลือกรูปนี้'}
                  disabled={!selected && quotaFull}
                  onClick={(e) => {
                    e.stopPropagation();
                    onToggleImage(index);
                  }}
                >
                  {selected ? (
                    <Icon name="check" size={14} />
                  ) : (
                    <span aria-hidden="true">+</span>
                  )}
                </button>
              </div>
            );
          })}
        </div>

        {quotaFull && (
          <p className="sync-quota-note">
            ครบโควตา {MAX_PRODUCT_IMAGES} รูปแล้ว (กันอีก 1 ช่องสำหรับ Character Sheet
            ตามลิมิต 50 รูปของ API)
          </p>
        )}
      </div>
    </section>
  );
}