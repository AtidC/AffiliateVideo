import { useRef, useState } from 'react';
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
  onSaveMapping?: (patch: { code: string; retain: string; ignore: string }) => Promise<void> | void;
  savingCode?: string | null;
  uploadingImages?: boolean;
  canAddMore?: boolean;
}

/**
 * Maps @Image1..N codes to the real selected thumbnails in a clean card list,
 * with inline editable retain/ignore textareas that auto-save on blur.
 */
export function ReferenceMappingBar({
  referenceImages,
  mappings,
  productImageCount,
  onAddImages,
  onRemoveProductImage,
  onSaveMapping,
  savingCode = null,
  uploadingImages = false,
  canAddMore = false,
}: ReferenceMappingBarProps) {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [drafts, setDrafts] = useState<Record<string, { retain: string; ignore: string }>>({});
  const resolvedProductCount =
    productImageCount !== undefined ? productImageCount : referenceImages.length;

  function handleFileChange(files: FileList | null) {
    if (!files || files.length === 0) return;
    onAddImages?.(Array.from(files));
    if (fileInputRef.current) fileInputRef.current.value = '';
  }

  function updateDraft(
    code: string,
    field: 'retain' | 'ignore',
    value: string,
    base: { retain: string; ignore: string },
  ) {
    setDrafts((prev) => ({
      ...prev,
      [code]: {
        ...(prev[code] ?? base),
        [field]: value,
      },
    }));
  }

  async function handleSave(code: string, submittedRetain: string, submittedIgnore: string) {
    if (!onSaveMapping) return;
    await onSaveMapping({ code, retain: submittedRetain, ignore: submittedIgnore });
    setDrafts((prev) => {
      const current = prev[code];
      if (
        !current ||
        current.retain !== submittedRetain ||
        current.ignore !== submittedIgnore
      ) {
        return prev;
      }
      const next = { ...prev };
      delete next[code];
      return next;
    });
  }

  function handleBlur(
    code: string,
    currentRetain: string,
    currentIgnore: string,
    base: { retain: string; ignore: string },
  ) {
    if (!onSaveMapping || savingCode === code) return;
    if (currentRetain === base.retain && currentIgnore === base.ignore) return;
    void handleSave(code, currentRetain, currentIgnore);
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
            const base = {
              retain: mapping?.retain ?? '',
              ignore: mapping?.ignore ?? '',
            };
            const draft = drafts[code];
            const currentRetain = draft ? draft.retain : base.retain;
            const currentIgnore = draft ? draft.ignore : base.ignore;
            const isSavingThis = savingCode === code;

            return (
              <figure className="studio-ref-card" key={`${image}-${index}`}>
                <div className="studio-ref-card__thumb">
                  <img src={image} alt={`รูปอ้างอิง ${code}`} loading="lazy" />
                  <span className="studio-ref-card__code">{code}</span>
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
                  {onSaveMapping ? (
                    <>
                      <label className="studio-ref-card__field">
                        <span className="studio-ref-card__field-label studio-ref-card__field-label--retain">
                          <span>คงไว้</span>
                          {isSavingThis && (
                            <span className="studio-ref-card__saving">กำลังบันทึก...</span>
                          )}
                        </span>
                        <textarea
                          className="m-field-input studio-ref-card__textarea"
                          rows={2}
                          value={currentRetain}
                          placeholder="จุดที่ต้องการคงไว้จากรูปนี้"
                          aria-label={`คงไว้ ${code}`}
                          onChange={(e) =>
                            updateDraft(code, 'retain', e.target.value, base)
                          }
                          onBlur={() =>
                            handleBlur(code, currentRetain, currentIgnore, base)
                          }
                        />
                      </label>
                      <label className="studio-ref-card__field">
                        <span className="studio-ref-card__field-label studio-ref-card__field-label--ignore">
                          ละเว้น
                        </span>
                        <textarea
                          className="m-field-input studio-ref-card__textarea"
                          rows={2}
                          value={currentIgnore}
                          placeholder="สิ่งที่ไม่ต้องการจากรูปนี้"
                          aria-label={`ละเว้น ${code}`}
                          onChange={(e) =>
                            updateDraft(code, 'ignore', e.target.value, base)
                          }
                          onBlur={() =>
                            handleBlur(code, currentRetain, currentIgnore, base)
                          }
                        />
                      </label>
                    </>
                  ) : mapping ? (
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
