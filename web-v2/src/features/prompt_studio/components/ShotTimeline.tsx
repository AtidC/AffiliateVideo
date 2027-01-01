import { type ReactNode, type TextareaHTMLAttributes, useId, useLayoutEffect, useRef, useState } from 'react';
import { Icon } from '../../../shared/ui';
import type { ParsedShot } from '../parser/happyWanPromptParser';
import { normalizeShotBeats, type ShotBeat } from '../videoPromptPlan';

export type ShotEditPatch = {
  beats?: ShotBeat[];
  action?: string;
  dialogue?: string;
  camera?: string;
};

export type LineEventKind = 'synced' | 'offscreen' | 'vo' | 'inner_monologue';

export interface LineEventParts {
  prefix: string;
  quote: string;
  kind: LineEventKind;
}

interface ShotTimelineProps {
  shots: ParsedShot[];
  noSpeech?: boolean;
  speakerSuggestions?: string[];
  onSaveShot: (shotIndex: number, patch: ShotEditPatch) => void;
}

const INLINE_TOKEN_RE = /(@(?:Image|Video|Audio)\d+|\{[^}]+\})/gi;

function normalizeLineKind(mode?: string): LineEventKind {
  switch ((mode ?? '').trim().toLowerCase()) {
    case 'offscreen':
      return 'offscreen';
    case 'vo':
      return 'vo';
    case 'inner_monologue':
      return 'inner_monologue';
    default:
      return 'synced';
  }
}

function splitDeliveryParts(raw: string): { action: string; tone: string } {
  const trimmed = raw.trim();
  if (!trimmed) return { action: '', tone: '' };
  const strippedLeading = trimmed.replace(/^(?:พูด)?(?:ด้วย)?น้ำเสียง\s*[:：]?\s*/, '');
  if (strippedLeading !== trimmed) {
    return { action: '', tone: strippedLeading.trim() };
  }
  const match = trimmed.match(/^(.*?)\s*(?:ด้วย)?น้ำเสียง\s*[:：]?\s*(.+)$/);
  if (match) {
    return { action: match[1].trim(), tone: match[2].trim() };
  }
  return { action: '', tone: trimmed };
}

export function formatLineEventParts(beat: ShotBeat): LineEventParts {
  const kind = normalizeLineKind(beat.mode);
  const { action, tone } = splitDeliveryParts(beat.delivery ?? '');
  const text = beat.text.trim();

  let defaultSpeaker = 'ตัวละคร';
  let prefix = '';
  switch (kind) {
    case 'offscreen':
    case 'vo':
    case 'inner_monologue': {
      defaultSpeaker =
        kind === 'offscreen' ? 'คนหลังกล้อง' : kind === 'vo' ? 'ผู้บรรยาย' : 'ตัวละคร';
      const modeTag =
        kind === 'offscreen'
          ? '(พูดนอกเฟรม)'
          : kind === 'vo'
            ? '(เสียงบรรยายคลอภาพ)'
            : '(คิดในใจ)';
      const speaker = beat.speaker?.trim() || defaultSpeaker;
      const base = action ? `${speaker} ${action} ${modeTag}` : `${speaker} ${modeTag}`;
      prefix = tone ? `${base} น้ำเสียง ${tone}` : base;
      break;
    }
    default: {
      const speaker = beat.speaker?.trim() || defaultSpeaker;
      if (action && tone) {
        prefix = `${speaker} ${action} พูดด้วยน้ำเสียง ${tone}`;
      } else if (tone.startsWith('พูด')) {
        prefix = `${speaker} ${tone}`;
      } else if (tone) {
        prefix = `${speaker} พูดด้วยน้ำเสียง ${tone}`;
      } else {
        prefix = `${speaker} พูด`;
      }
      break;
    }
  }

  return {
    prefix,
    quote: `"${text}"`,
    kind,
  };
}

export function isStandaloneSfx(text: string): boolean {
  const trimmed = text.trim();
  if (!trimmed) return false;
  if (trimmed.startsWith('{') && trimmed.endsWith('}') && trimmed.indexOf('}') === trimmed.length - 1) {
    return true;
  }
  return /^เสียง(?!พูด|บรรยาย|ในใจ|คนพูด)\S/.test(trimmed);
}

function renderDirectionTokens(text: string): ReactNode[] {
  const parts: ReactNode[] = [];
  let lastIndex = 0;
  let key = 0;
  INLINE_TOKEN_RE.lastIndex = 0;
  let match: RegExpExecArray | null;
  while ((match = INLINE_TOKEN_RE.exec(text)) !== null) {
    if (match.index > lastIndex) {
      parts.push(text.slice(lastIndex, match.index));
    }
    const token = match[0];
    if (token.startsWith('{') && token.endsWith('}')) {
      parts.push(
        <span key={`sfx-${key++}`} className="m-inline-sfx">
          {token.slice(1, -1).trim()}
        </span>,
      );
    } else {
      parts.push(
        <span key={`img-${key++}`} className="m-inline-chip">
          {token}
        </span>,
      );
    }
    lastIndex = match.index + token.length;
  }
  if (lastIndex < text.length) {
    parts.push(text.slice(lastIndex));
  }
  return parts;
}

interface TimelineDisplayEvent {
  key: string;
  beatType: 'direction' | 'line';
  text?: string;
  isSfxOnly?: boolean;
  line?: LineEventParts;
}

function buildDisplayEvents(beats: ShotBeat[]): TimelineDisplayEvent[] {
  const events: TimelineDisplayEvent[] = [];
  beats.forEach((beat, bIdx) => {
    if (beat.type === 'line') {
      const trimmed = beat.text.trim();
      if (!trimmed) return;
      events.push({
        key: `line-${bIdx}`,
        beatType: 'line',
        line: formatLineEventParts(beat),
      });
      return;
    }
    const subLines = beat.text
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line.length > 0);
    subLines.forEach((lineText, sIdx) => {
      events.push({
        key: `dir-${bIdx}-${sIdx}`,
        beatType: 'direction',
        text: lineText,
        isSfxOnly: isStandaloneSfx(lineText),
      });
    });
  });
  return events;
}

function AutoGrowTextarea({
  value,
  className,
  ...props
}: TextareaHTMLAttributes<HTMLTextAreaElement> & { value: string }) {
  const ref = useRef<HTMLTextAreaElement | null>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${el.scrollHeight}px`;
  }, [value]);
  return (
    <textarea
      ref={ref}
      rows={1}
      value={value}
      className={className}
      {...props}
    />
  );
}

export function expandBeatsForEditor(
  shot: Parameters<typeof normalizeShotBeats>[0],
): ShotBeat[] {
  const normalized = normalizeShotBeats(shot);
  const expanded: ShotBeat[] = [];
  for (const beat of normalized) {
    if (beat.type === 'line') {
      expanded.push({ ...beat });
      continue;
    }
    const subLines = beat.text
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line.length > 0);
    if (subLines.length === 0) {
      continue;
    }
    for (const lineText of subLines) {
      expanded.push({ type: 'direction', text: lineText });
    }
  }
  return expanded.length > 0 ? expanded : [{ type: 'direction', text: '' }];
}

function getBeatDotModifier(beat: ShotBeat): string {
  if (beat.type === 'line') {
    const kind = normalizeLineKind(beat.mode);
    if (kind === 'inner_monologue') return ' m-edit-row--inner';
    if (kind === 'vo') return ' m-edit-row--vo';
    if (kind === 'offscreen') return ' m-edit-row--offscreen';
    return ' m-edit-row--line';
  }
  return isStandaloneSfx(beat.text) ? ' m-edit-row--sfx' : '';
}

function cleanBeatsForSave(draft: ShotBeat[]): ShotBeat[] {
  return draft
    .map((beat): ShotBeat | null => {
      const text = beat.text.trim();
      if (!text) return null;
      if ((beat.type ?? '').trim().toLowerCase() === 'line') {
        const speaker = beat.speaker?.trim();
        const delivery = beat.delivery?.trim();
        const mode = beat.mode?.trim() || 'synced';
        return {
          type: 'line',
          ...(speaker ? { speaker } : {}),
          mode,
          ...(delivery ? { delivery } : {}),
          text,
        };
      }
      return { type: 'direction', text };
    })
    .filter((beat): beat is ShotBeat => beat !== null);
}

export function ShotTimeline({
  shots,
  noSpeech = false,
  speakerSuggestions = [],
  onSaveShot,
}: ShotTimelineProps) {
  const stripRef = useRef<HTMLDivElement | null>(null);
  const datalistId = useId();
  const [activeIdx, setActiveIdx] = useState(0);
  const [editingShot, setEditingShot] = useState<ParsedShot | null>(null);
  const [beatsDraft, setBeatsDraft] = useState<ShotBeat[]>([]);

  function handleScroll() {
    const el = stripRef.current;
    if (!el || shots.length === 0) return;
    const cardEl = el.querySelector('.m-shot-card-btn') as HTMLElement | null;
    const step = cardEl ? cardEl.offsetWidth + 10 : 274;
    setActiveIdx(Math.max(0, Math.min(shots.length - 1, Math.round(el.scrollLeft / step))));
  }

  function openEdit(shot: ParsedShot) {
    setBeatsDraft(expandBeatsForEditor(shot));
    setEditingShot(shot);
  }

  function updateBeat(idx: number, patch: Partial<ShotBeat>) {
    setBeatsDraft((prev) =>
      prev.map((item, i) => (i === idx ? { ...item, ...patch } : item)),
    );
  }

  function moveBeat(idx: number, delta: -1 | 1) {
    setBeatsDraft((prev) => {
      const target = idx + delta;
      if (target < 0 || target >= prev.length) return prev;
      const next = [...prev];
      const [moved] = next.splice(idx, 1);
      next.splice(target, 0, moved);
      return next;
    });
  }

  function removeBeat(idx: number) {
    setBeatsDraft((prev) => {
      if (prev.length <= 1) return prev;
      return prev.filter((_, i) => i !== idx);
    });
  }

  function addDirectionBeat() {
    setBeatsDraft((prev) => [...prev, { type: 'direction', text: '' }]);
  }

  function addLineBeat() {
    setBeatsDraft((prev) => [
      ...prev,
      {
        type: 'line',
        speaker: speakerSuggestions[0] ?? '',
        mode: 'synced',
        delivery: '',
        text: '',
      },
    ]);
  }

  const cleanedDraft = cleanBeatsForSave(beatsDraft);
  const canSave = cleanedDraft.length > 0;

  function saveEdit() {
    if (!editingShot || !canSave) return;
    onSaveShot(editingShot.index, { beats: cleanedDraft });
    setEditingShot(null);
  }

  return (
    <section className="m-storyboard" aria-label="Shot List">
      <div className="m-section-head m-sb-section-head">
        <div className="m-shot-list-head__left">
          <span>Shot List</span>
          <span className="m-shot-list-head__hint">ปัดซ้าย-ขวา</span>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <div className="studio-shot-dots" aria-hidden="true">
            {shots.map((s, i) => (
              <i key={s.index} className={i === activeIdx ? 'active' : undefined} />
            ))}
          </div>
          <span className="tabular-nums">
            {Math.min(activeIdx + 1, shots.length)} / {shots.length}
          </span>
        </div>
      </div>

      <div className="m-shot-strip-compact" ref={stripRef} onScroll={handleScroll}>
        {shots.map((shot) => {
          const beats = normalizeShotBeats(shot);
          const events = buildDisplayEvents(beats);
          const lineCount = events.filter((e) => e.beatType === 'line').length;

          return (
            <button
              key={shot.index}
              type="button"
              className="m-shot-card-btn"
              onClick={() => openEdit(shot)}
            >
              <div className="m-shot-card-foot">
                <span className="tabular-nums">
                  {shot.range || `Shot ${shot.index}`}{shot.tag ? ` · ${shot.tag}` : ''}
                </span>
                <span style={{ color: '#ffc400', fontWeight: 700 }}>แก้ไข ›</span>
              </div>

              <div className="m-shot-beats-body">
                <ol className="m-event-list">
                  {events.map((event) => {
                    if (event.beatType === 'line' && event.line) {
                      const modifier =
                        event.line.kind === 'inner_monologue'
                          ? ' m-event-item--inner'
                          : event.line.kind === 'vo'
                            ? ' m-event-item--vo'
                            : event.line.kind === 'offscreen'
                              ? ' m-event-item--offscreen'
                              : ' m-event-item--line';
                      return (
                        <li key={event.key} className={`m-event-item${modifier}`}>
                          <span className="m-event-dot" aria-hidden="true" />
                          <div className="m-event-content">
                            <span className="m-event-prefix">{event.line.prefix}</span>{' '}
                            <span className="m-event-quote">{event.line.quote}</span>
                          </div>
                        </li>
                      );
                    }
                    return (
                      <li
                        key={event.key}
                        className={`m-event-item${event.isSfxOnly ? ' m-event-item--sfx' : ''}`}
                      >
                        <span className="m-event-dot" aria-hidden="true" />
                        <div className="m-event-content">
                          {renderDirectionTokens(event.text ?? '')}
                        </div>
                      </li>
                    );
                  })}
                </ol>
                {lineCount === 0 && (
                  <div className="m-beat-silent">ไม่มีเสียงพูด · เน้นภาพและเสียงประกอบ</div>
                )}
              </div>
            </button>
          );
        })}
      </div>

      {editingShot && (
        <div
          className="m-sheet-backdrop"
          onClick={(e) => {
            if (e.target === e.currentTarget) setEditingShot(null);
          }}
        >
          <div className="m-sheet">
            <div className="m-sheet__grab" />
            <div className="m-sheet__head">
              <div className="m-edit-head-title">
                <span>แก้ Shot {editingShot.index}</span>
                {editingShot.range && (
                  <span className="m-edit-head-range tabular-nums">{editingShot.range}</span>
                )}
              </div>
              <button
                type="button"
                className="m-icon-btn plain"
                aria-label="ปิด"
                onClick={() => setEditingShot(null)}
              >
                <Icon name="x" size={18} />
              </button>
            </div>
            <div className="m-sheet__body">
              {speakerSuggestions.length > 0 && (
                <datalist id={datalistId}>
                  {speakerSuggestions.map((name) => (
                    <option key={name} value={name} />
                  ))}
                </datalist>
              )}

              <ol className="m-edit-timeline">
                {beatsDraft.map((beat, idx) => {
                  const isLine = beat.type === 'line';
                  return (
                    <li
                      key={idx}
                      className={`m-edit-row${getBeatDotModifier(beat)}`}
                    >
                      <span className="m-event-dot" aria-hidden="true" />
                      <div className="m-edit-row__main">
                        {isLine ? (
                          <>
                            <div className="m-edit-line-meta">
                              <input
                                type="text"
                                className="m-edit-pill-input is-speaker"
                                list={speakerSuggestions.length > 0 ? datalistId : undefined}
                                placeholder="ผู้พูด"
                                aria-label="ผู้พูด"
                                value={beat.speaker ?? ''}
                                onChange={(e) => updateBeat(idx, { speaker: e.target.value })}
                              />
                              <select
                                className="m-edit-pill-input is-mode"
                                aria-label="รูปแบบการพูด"
                                value={beat.mode || 'synced'}
                                onChange={(e) => updateBeat(idx, { mode: e.target.value })}
                              >
                                <option value="synced">พูดในกล้อง</option>
                                <option value="offscreen">พูดนอกเฟรม</option>
                                <option value="vo">เสียงบรรยายคลอภาพ</option>
                                <option value="inner_monologue">คิดในใจ</option>
                              </select>
                              <input
                                type="text"
                                className="m-edit-pill-input is-delivery"
                                placeholder="น้ำเสียง"
                                aria-label="น้ำเสียง"
                                value={beat.delivery ?? ''}
                                onChange={(e) => updateBeat(idx, { delivery: e.target.value })}
                              />
                            </div>
                            <div className="m-edit-quote-wrap">
                              <span className="m-edit-quote-mark" aria-hidden="true">“</span>
                              <AutoGrowTextarea
                                className="m-edit-line-input m-edit-quote-input"
                                placeholder="คำพูดภาษาไทย..."
                                aria-label="คำพูดภาษาไทย"
                                value={beat.text}
                                onChange={(e) => updateBeat(idx, { text: e.target.value })}
                              />
                              <span className="m-edit-quote-mark" aria-hidden="true">”</span>
                            </div>
                          </>
                        ) : (
                          <AutoGrowTextarea
                            className="m-edit-line-input"
                            placeholder="เหตุการณ์ เช่น เพลงหยุดกะทันหัน, กล้อง zoom in, เสียงผ้าเสียดสีเบา ๆ..."
                            aria-label={`เหตุการณ์จังหวะที่ ${idx + 1}`}
                            value={beat.text}
                            onChange={(e) => updateBeat(idx, { text: e.target.value })}
                          />
                        )}
                      </div>
                      <div className="m-edit-row-actions">
                        <button
                          type="button"
                          className="m-edit-icon-btn"
                          aria-label="เลื่อนขึ้น"
                          disabled={idx === 0}
                          onClick={() => moveBeat(idx, -1)}
                        >
                          ↑
                        </button>
                        <button
                          type="button"
                          className="m-edit-icon-btn"
                          aria-label="เลื่อนลง"
                          disabled={idx === beatsDraft.length - 1}
                          onClick={() => moveBeat(idx, 1)}
                        >
                          ↓
                        </button>
                        <button
                          type="button"
                          className="m-edit-icon-btn danger"
                          aria-label="ลบจังหวะนี้"
                          disabled={beatsDraft.length <= 1}
                          onClick={() => removeBeat(idx)}
                        >
                          ×
                        </button>
                      </div>
                    </li>
                  );
                })}
              </ol>

              <div className="m-edit-add-row">
                <button
                  type="button"
                  className="m-edit-add-btn"
                  onClick={addDirectionBeat}
                >
                  + เหตุการณ์
                </button>
                {!noSpeech && (
                  <button
                    type="button"
                    className="m-edit-add-btn is-line"
                    onClick={addLineBeat}
                  >
                    + บทพูด
                  </button>
                )}
              </div>
            </div>
            <div className="m-sheet__foot">
              {!canSave && (
                <div className="m-beat-error" role="alert">
                  ต้องมีอย่างน้อย 1 เหตุการณ์หรือบทพูดที่ไม่ว่าง
                </div>
              )}
              <button
                type="button"
                className="m-cta-lg"
                disabled={!canSave}
                onClick={saveEdit}
              >
                บันทึกช็อต
              </button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
