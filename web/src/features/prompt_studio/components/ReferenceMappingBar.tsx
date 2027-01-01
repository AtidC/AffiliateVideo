import { useRef } from 'react';
import { Button, Icon } from '../../../shared/ui';
import {
  MAX_PRODUCT_IMAGES,
  type ParsedRefMapping,
} from '../parser/happyWanPromptParser';

interface ReferenceMappingBarProps {
  referenceImages: string[];
  mappings: ParsedRefMapping[];
  productImageCount?: number;
  onAddImages?: (files: File[]) => void;
  onRemoveProductImage?: (index: number) => void;
  uploadingImages?: boolean;
  canAddMore?: boolean;
}

/**
 * Maps @Image1..N codes to the real selected thumbnails in a clean horizontal
 * card grid matching the Warm Editorial Studio mockup.
 */
export function ReferenceMappingBar({
  referenceImages,
  mappings,
  productImageCount,
  onAddImages,
  onRemoveProductImage,
  uploadingImages = false,
  canAddMore = false,
}: ReferenceMappingBarProps) {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const resolvedProductCount =
    productImageCount !== undefined ? productImageCount : referenceImages.length;

  function handleFileChange(files: FileList | null) {
    if (!files || files.length === 0) return;
    onAddImages?.(Array.from(files));
    if (fileInputRef.current) fileInputRef.current.value = '';
  }

  return (
    <div className="studio-ref-wrap">
      {referenceImages.length === 0 ? (
        <p className="muted small" style={{ margin: 0 }}>
          ยังไม่มีรูปอ้างอิงที่เลือกไว้
        </p>
      ) : (
        <div className="studio-ref-grid" aria-label="การจับคู่รูปอ้างอิง">
          {referenceImages.map((image, index) => {
            const code = `@Image${index + 1}`;
            const isCharacter = index >= resolvedProductCount;
            const canRemove =
              !isCharacter &&
              onRemoveProductImage !== undefined &&
              resolvedProductCount > 1;
            const mapping = mappings.find(
              (m) => m.code.toLowerCase() === code.toLowerCase(),
            );
            return (
              <figure className="studio-ref-card" key={`${image}-${index}`}>
                <div className="studio-ref-card__thumb">
                  <img src={image} alt={`รูปอ้างอิง ${code}`} loading="lazy" />
                  {canRemove && (
                    <button
                      type="button"
                      className="studio-ref-card__remove"
                      aria-label="ลบรูปสินค้านี้"
                      title="ลบรูปสินค้านี้"
                      disabled={uploadingImages}
                      onClick={() => onRemoveProductImage?.(index)}
                    >
                      ×
                    </button>
                  )}
                  {isCharacter && (
                    <span className="studio-ref-card__char-badge">ตัวละคร</span>
                  )}
                </div>
                <figcaption className="studio-ref-card__body">
                  <span className="studio-ref-card__code">{code}</span>
                  {mapping ? (
                    <>
                      <div className="studio-ref-card__retain">
                        คงไว้: {mapping.retain || '—'}
                      </div>
                      {mapping.ignore && (
                        <div className="studio-ref-card__ignore">
                          ละเว้น: {mapping.ignore}
                        </div>
                      )}
                    </>
                  ) : (
                    <div className="studio-ref-card__role">
                      {isCharacter ? 'รูปอ้างอิงตัวละคร' : 'รูปอ้างอิงสินค้าหลัก'}
                    </div>
                  )}
                </figcaption>
              </figure>
            );
          })}
        </div>
      )}

      {onAddImages && canAddMore && (
        <div className="studio-ref-toolbar">
          <input
            ref={fileInputRef}
            type="file"
            accept="image/jpeg,image/png,image/webp"
            multiple
            hidden
            onChange={(e) => handleFileChange(e.target.files)}
          />
          <Button
            variant="outline"
            size="sm"
            loading={uploadingImages}
            onClick={() => fileInputRef.current?.click()}
          >
            <Icon name="upload" size={14} />
            + เพิ่มรูปสินค้า
          </Button>
          <span className="muted small tabular-nums">
            รูปสินค้า {resolvedProductCount} / {MAX_PRODUCT_IMAGES} รูป
          </span>
        </div>
      )}
    </div>
  );
}
