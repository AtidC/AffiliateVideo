import { useState } from 'react';
import { Icon } from '../../../shared/ui';
import {
  buildDeterministicReferences,
  formatSecondsMMSS,
  type CastMemberSpec,
  type ClipAudioSpec,
  type VideoReferenceItem,
} from '../videoPromptPlan';

export interface ReferenceMappingSummary {
  code: string;
  role?: string;
  retain?: string;
  ignore?: string;
}

export interface ReferenceListItem {
  code: string;
  kind: 'image' | 'video' | 'audio';
  refType: string;
  url: string;
  label: string;
  tooltip?: string;
}

export interface BuildReferenceListInput {
  productImages: string[];
  characterImageUrl?: string | null;
  sceneImageUrl?: string | null;
  cast?: CastMemberSpec[];
  clipAudio?: ClipAudioSpec | null;
  voiceAudioUrl?: string | null;
  secondaryVoiceAudioUrl?: string | null;
  videoReferences?: VideoReferenceItem[];
  mappings?: ReferenceMappingSummary[];
}

export function buildReferenceListItems(
  input: BuildReferenceListInput,
): ReferenceListItem[] {
  const refs = buildDeterministicReferences(input);
  const cast = input.cast ?? [];
  const clipAudio = input.clipAudio ?? null;
  const useCastModel = cast.length > 0 || clipAudio !== null;

  const charLabels: string[] = [];
  if (useCastModel) {
    for (const member of cast) {
      if (member.visualSource !== 'offscreen' && member.imageUrl?.trim()) {
        charLabels.push(member.name?.trim() || 'ตัวละคร');
      }
    }
  } else if (input.characterImageUrl?.trim()) {
    charLabels.push('ตัวละคร');
  }

  const videoLabels: string[] = [];
  for (const vr of input.videoReferences ?? []) {
    if (!vr.url.trim()) continue;
    videoLabels.push(
      vr.endSec > vr.startSec
        ? `${formatSecondsMMSS(vr.startSec)}–${formatSecondsMMSS(vr.endSec)}`
        : 'วิดีโอ',
    );
  }

  const mappings = input.mappings ?? [];
  let imageIdx = 0;
  let videoIdx = 0;
  let audioIdx = 0;
  let charCursor = 0;
  let videoCursor = 0;

  return refs.map((ref) => {
    let code = '';
    let kind: ReferenceListItem['kind'] = 'image';
    let label = 'สื่ออ้างอิง';

    if (ref.type === 'product_image') {
      imageIdx += 1;
      code = `@Image${imageIdx}`;
      kind = 'image';
      label = 'สินค้า';
    } else if (ref.type === 'character_image') {
      imageIdx += 1;
      code = `@Image${imageIdx}`;
      kind = 'image';
      label = charLabels[charCursor++] ?? 'ตัวละคร';
    } else if (ref.type === 'scene_image') {
      imageIdx += 1;
      code = `@Image${imageIdx}`;
      kind = 'image';
      label = 'ฉาก';
    } else if (ref.type === 'reference_video') {
      videoIdx += 1;
      code = `@Video${videoIdx}`;
      kind = 'video';
      label = videoLabels[videoCursor++] ?? 'วิดีโอ';
    } else if (ref.type === 'bgm_audio') {
      audioIdx += 1;
      code = `@Audio${audioIdx}`;
      kind = 'audio';
      label = 'BGM';
    } else {
      audioIdx += 1;
      code = `@Audio${audioIdx}`;
      kind = 'audio';
      label = 'เสียงพูด';
    }

    const mapping = mappings.find(
      (m) => m.code.toLowerCase() === code.toLowerCase(),
    );
    const tooltipParts = [
      mapping?.role?.trim(),
      mapping?.retain?.trim() ? `คงไว้: ${mapping.retain.trim()}` : '',
    ].filter(Boolean);

    return {
      code,
      kind,
      refType: ref.type,
      url: ref.url,
      label,
      ...(tooltipParts.length > 0 ? { tooltip: tooltipParts.join(' · ') } : {}),
    };
  });
}

interface ReferenceListStripProps extends BuildReferenceListInput {
  onManage?: () => void;
}

export function ReferenceListStrip({
  onManage,
  ...input
}: ReferenceListStripProps) {
  const [previewItem, setPreviewItem] = useState<ReferenceListItem | null>(null);
  const items = buildReferenceListItems(input);

  return (
    <section className="m-ref-section" aria-label="Reference Mapping">
      <div className="m-section-head m-sb-section-head">
        <span>Reference Mapping</span>
        <div className="m-ref-section__meta">
          <span className="tabular-nums">{items.length} รายการ</span>
          {onManage && (
            <button
              type="button"
              className="m-ref-manage-btn"
              onClick={onManage}
            >
              จัดการ ›
            </button>
          )}
        </div>
      </div>

      {items.length === 0 ? (
        <p className="m-ref-empty">ยังไม่มีสื่ออ้างอิง</p>
      ) : (
        <div className="m-ref-strip">
          {items.map((item) => {
            if (item.kind === 'audio') {
              return (
                <div
                  key={`${item.code}-${item.url}`}
                  className="m-ref-card m-ref-card--audio"
                  title={item.tooltip ?? `${item.code} · ${item.label}`}
                >
                  <div className="m-ref-card__media m-ref-card__media--audio">
                    <Icon
                      name={item.refType === 'bgm_audio' ? 'music' : 'volume'}
                      size={18}
                    />
                    <span className="m-ref-card__code">{item.code}</span>
                  </div>
                  <div className="m-ref-card__label">{item.label}</div>
                </div>
              );
            }

            if (item.kind === 'video') {
              return (
                <div
                  key={`${item.code}-${item.url}`}
                  className="m-ref-card"
                  title={item.tooltip ?? `${item.code} · ${item.label}`}
                >
                  <div className="m-ref-card__media">
                    <video src={item.url} muted playsInline preload="metadata" />
                    <span className="m-ref-card__code">{item.code}</span>
                  </div>
                  <div className="m-ref-card__label tabular-nums">{item.label}</div>
                </div>
              );
            }

            return (
              <button
                key={`${item.code}-${item.url}`}
                type="button"
                className="m-ref-card m-ref-card--btn"
                title={item.tooltip ?? `${item.code} · ${item.label}`}
                aria-label={`ดูรูป ${item.code} ${item.label}`}
                onClick={() => setPreviewItem(item)}
              >
                <div className="m-ref-card__media">
                  <img
                    src={item.url}
                    alt={`${item.code} ${item.label}`}
                    loading="lazy"
                  />
                  <span className="m-ref-card__code">{item.code}</span>
                </div>
                <div className="m-ref-card__label">{item.label}</div>
              </button>
            );
          })}
        </div>
      )}

      {previewItem && previewItem.kind === 'image' && (
        <div
          className="gallery"
          role="dialog"
          aria-modal="true"
          aria-label={`ตัวอย่าง ${previewItem.code}`}
          onClick={(e) => {
            if (e.target === e.currentTarget) setPreviewItem(null);
          }}
        >
          <div className="gallery-bar">
            <div className="title">
              {previewItem.code} · {previewItem.label}
            </div>
            <button
              type="button"
              className="icon-button"
              style={{ color: '#fff' }}
              aria-label="ปิดตัวอย่าง"
              onClick={() => setPreviewItem(null)}
            >
              <Icon name="x" size={20} />
            </button>
          </div>
          <div className="gallery-body">
            <img
              src={previewItem.url}
              alt={`${previewItem.code} ${previewItem.label}`}
            />
          </div>
        </div>
      )}
    </section>
  );
}
