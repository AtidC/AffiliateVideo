import { useRef } from 'react';
import { Button, Icon } from '../../../shared/ui';
import { MAX_REFERENCE_VIDEOS } from '../createProjectRules';
import {
  VIDEO_PURPOSE_LABELS,
  formatSecondsMMSS,
  parseMMSS,
  type VideoReferenceItem,
  type VideoReferencePurpose,
} from '../../prompt_studio/videoPromptPlan';

interface VideoReferencePickerProps {
  items: VideoReferenceItem[];
  onAddFiles: (files: File[]) => void;
  onChange: (index: number, patch: Partial<VideoReferenceItem>) => void;
  onRemove: (index: number) => void;
  disabled?: boolean;
}

const PURPOSE_OPTIONS = Object.entries(VIDEO_PURPOSE_LABELS) as Array<
  [VideoReferencePurpose, string]
>;

export function VideoReferencePicker({
  items,
  onAddFiles,
  onChange,
  onRemove,
  disabled = false,
}: VideoReferencePickerProps) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const videoElsRef = useRef<Array<HTMLVideoElement | null>>([]);
  const canAddMore = items.length < MAX_REFERENCE_VIDEOS;

  function handleFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    onAddFiles(Array.from(files));
    if (inputRef.current) inputRef.current.value = '';
  }

  return (
    <section className="ui-card sync-card" aria-label="วิดีโออ้างอิง (Video Reference)">
      <div className="row between" style={{ gap: 8, flexWrap: 'wrap', alignItems: 'flex-start' }}>
        <div>
          <h2 className="sync-card__title" style={{ margin: 0 }}>
            วิดีโออ้างอิง (Video Reference){' '}
            <span className="sync-card__optional">(ไม่บังคับ)</span>
          </h2>
          <p className="sync-card__subtitle">
            แนบคลิป .mp4 (สูงสุด {MAX_REFERENCE_VIDEOS} คลิป) แล้วระบุช่วง Timeline และสิ่งที่ต้องการอ้างอิง
          </p>
        </div>
        {canAddMore && (
          <>
            <input
              ref={inputRef}
              type="file"
              accept="video/mp4,.mp4"
              multiple
              hidden
              onChange={(e) => handleFiles(e.target.files)}
            />
            <Button
              variant="outline"
              size="sm"
              disabled={disabled}
              onClick={() => inputRef.current?.click()}
            >
              <Icon name="video" size={14} />
              + เพิ่มวิดีโออ้างอิง
            </Button>
          </>
        )}
      </div>

      {items.length > 0 && (
        <div className="video-ref-list">
          {items.map((item, idx) => (
            <div className="video-ref-card" key={`${item.url}-${idx}`}>
              <div className="video-ref-card__head">
                <span className="studio-ref-card__code">@Video{idx + 1}</span>
                <span className="muted small tabular-nums">
                  ช่วง {formatSecondsMMSS(item.startSec)}–{formatSecondsMMSS(item.endSec)}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={disabled}
                  onClick={() => onRemove(idx)}
                >
                  ลบ
                </Button>
              </div>

              <video
                ref={(el) => {
                  videoElsRef.current[idx] = el;
                }}
                className="video-ref-card__player"
                controls
                playsInline
                preload="metadata"
                src={item.url}
                onLoadedMetadata={(e) => {
                  const dur = e.currentTarget.duration;
                  if (Number.isFinite(dur) && dur > 0 && item.endSec <= item.startSec) {
                    onChange(idx, { endSec: Math.min(Math.round(dur), 15) });
                  }
                }}
                aria-label={`ตัวอย่างวิดีโออ้างอิง @Video${idx + 1}`}
              />

              <div className="video-ref-timeline-row">
                <label className="video-ref-field">
                  <span className="video-ref-field__label">เริ่ม (MM:SS)</span>
                  <input
                    type="text"
                    className="text-field tabular-nums"
                    defaultValue={formatSecondsMMSS(item.startSec)}
                    key={`start-${item.url}-${item.startSec}`}
                    onBlur={(e) => {
                      const sec = parseMMSS(e.target.value);
                      if (sec !== null) onChange(idx, { startSec: sec });
                    }}
                    placeholder="00:05"
                  />
                </label>
                <label className="video-ref-field">
                  <span className="video-ref-field__label">จบ (MM:SS)</span>
                  <input
                    type="text"
                    className="text-field tabular-nums"
                    defaultValue={formatSecondsMMSS(item.endSec)}
                    key={`end-${item.url}-${item.endSec}`}
                    onBlur={(e) => {
                      const sec = parseMMSS(e.target.value);
                      if (sec !== null) onChange(idx, { endSec: sec });
                    }}
                    placeholder="00:10"
                  />
                </label>
              </div>

              <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={disabled}
                  onClick={() => {
                    const el = videoElsRef.current[idx];
                    if (el) onChange(idx, { startSec: Math.floor(el.currentTime) });
                  }}
                >
                  ตั้งเริ่มจากเวลาที่เล่น
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={disabled}
                  onClick={() => {
                    const el = videoElsRef.current[idx];
                    if (el) onChange(idx, { endSec: Math.max(Math.ceil(el.currentTime), item.startSec + 1) });
                  }}
                >
                  ตั้งจบจากเวลาที่เล่น
                </Button>
              </div>

              <label className="video-ref-field">
                <span className="video-ref-field__label">ใช้เพื่อ Reference อะไร</span>
                <select
                  className="text-field"
                  value={item.purpose}
                  onChange={(e) =>
                    onChange(idx, { purpose: e.target.value as VideoReferencePurpose })
                  }
                >
                  {PURPOSE_OPTIONS.map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>

              <label className="video-ref-field">
                <span className="video-ref-field__label">
                  รายละเอียดสิ่งที่ต้องการอ้างอิง{' '}
                  {item.purpose === 'other' ? (
                    <span style={{ color: 'var(--color-danger)' }}>*</span>
                  ) : (
                    <span className="sync-card__optional">(ไม่บังคับ)</span>
                  )}
                </span>
                <input
                  type="text"
                  className="text-field"
                  value={item.note ?? ''}
                  onChange={(e) => onChange(idx, { note: e.target.value })}
                  placeholder="เช่น ท่าเทเฟรนช์ฟรายส์ลงตะกร้า, จังหวะซูมเข้าหน้าสินค้า"
                />
              </label>

              <label className="video-ref-field">
                <span className="video-ref-field__label">
                  จังหวะที่จะเรียกใช้ในวิดีโอใหม่{' '}
                  <span className="sync-card__optional">(ไม่บังคับ)</span>
                </span>
                <input
                  type="text"
                  className="text-field"
                  value={item.timingHint ?? ''}
                  onChange={(e) => onChange(idx, { timingHint: e.target.value })}
                  placeholder="เช่น ช่วงสาธิตสินค้า, ช็อตเปิดคลิป 0–4 วิ"
                />
              </label>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
