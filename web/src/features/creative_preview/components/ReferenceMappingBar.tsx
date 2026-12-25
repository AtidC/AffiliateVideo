import type { ParsedRefMapping } from '../parser/happyWanPromptParser';

interface ReferenceMappingBarProps {
  referenceImages: string[];
  mappings: ParsedRefMapping[];
}

/**
 * Maps @Image1..N codes to the real selected thumbnails in a clean horizontal
 * card grid matching the Warm Editorial Studio mockup.
 */
export function ReferenceMappingBar({
  referenceImages,
  mappings,
}: ReferenceMappingBarProps) {
  if (referenceImages.length === 0) {
    return (
      <p className="muted small" style={{ margin: 0 }}>
        ยังไม่มีรูปอ้างอิงที่เลือกไว้
      </p>
    );
  }

  return (
    <div className="studio-ref-grid" aria-label="การจับคู่รูปอ้างอิง">
      {referenceImages.map((image, index) => {
        const code = `@Image${index + 1}`;
        const mapping = mappings.find(
          (m) => m.code.toLowerCase() === code.toLowerCase(),
        );
        return (
          <figure className="studio-ref-card" key={`${image}-${index}`}>
            <div className="studio-ref-card__thumb">
              <img src={image} alt={`รูปอ้างอิง ${code}`} loading="lazy" />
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
                <div className="studio-ref-card__role">รูปอ้างอิงสินค้าหลัก</div>
              )}
            </figcaption>
          </figure>
        );
      })}
    </div>
  );
}
