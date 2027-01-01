import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Button, Icon, LoadingState, type IconName } from '../../../shared/ui';
import { listCharacters, type CharacterAssetView } from '../../characters/charactersRepository';
import type { CharacterMode } from '../createProjectRules';

interface CharacterPickerProps {
  mode: CharacterMode;
  onModeChange: (mode: CharacterMode) => void;
  characterImageUrl: string | null;
  onCharacterImageChange: (url: string | null) => void;
  faceConsent: boolean;
  onFaceConsentChange: (consent: boolean) => void;
  selectedCharacterId?: string | null;
  onSelectedCharacterChange?: (
    char: { id: string; sourceUri: string; voiceAudioUri?: string } | null,
  ) => void;
  onCharacterFileSelected?: (file: File, previewUrl: string) => void;
  characterName?: string;
  onCharacterNameChange?: (name: string) => void;
  voiceAudioUrl?: string | null;
  voiceFileName?: string;
  hasNewVoiceFile?: boolean;
  voiceConsent?: boolean;
  onVoiceFileSelected?: (file: File, previewUrl: string) => void;
  onVoiceClear?: () => void;
  onVoiceConsentChange?: (consent: boolean) => void;
  secondaryVoiceAudioUrl?: string | null;
  secondaryVoiceFileName?: string;
  hasNewSecondaryVoiceFile?: boolean;
  onSecondaryVoiceFileSelected?: (file: File, previewUrl: string) => void;
  onSecondaryVoiceClear?: () => void;
}

const OPTIONS: Array<{
  mode: CharacterMode;
  icon: IconName;
  title: string;
  description: string;
}> = [
  {
    mode: 'ai',
    icon: 'sparkles',
    title: 'ให้ AI ออกแบบตัวละครให้',
    description: 'แนะนำ · ไม่ต้องอัปโหลดรูป เหมาะกับคลิปทั่วไป',
  },
  {
    mode: 'none',
    icon: 'mic',
    title: 'ไม่มีบุคคลในวิดีโอ (บรรยาย / โชว์สินค้า)',
    description: 'โชว์สินค้าหรือมือสาธิตพร้อมเสียงพากย์บรรยาย Off-Screen',
  },
  {
    mode: 'upload',
    icon: 'upload',
    title: 'ใช้รูปใบหน้าของฉัน / ผู้ที่อนุญาต',
    description: 'ต้องติ๊กยินยอมการใช้ใบหน้าก่อนดำเนินการ',
  },
  {
    mode: 'saved',
    icon: 'character',
    title: 'เลือกตัวละครที่บันทึกไว้',
    description: 'ใช้ซ้ำจากคลัง “ตัวละครของฉัน”',
  },
];

export function CharacterPicker({
  mode,
  onModeChange,
  characterImageUrl,
  onCharacterImageChange,
  faceConsent,
  onFaceConsentChange,
  selectedCharacterId,
  onSelectedCharacterChange,
  onCharacterFileSelected,
  characterName,
  onCharacterNameChange,
  voiceAudioUrl,
  voiceFileName,
  hasNewVoiceFile = false,
  voiceConsent = false,
  onVoiceFileSelected,
  onVoiceClear,
  onVoiceConsentChange,
  secondaryVoiceAudioUrl,
  secondaryVoiceFileName,
  hasNewSecondaryVoiceFile = false,
  onSecondaryVoiceFileSelected,
  onSecondaryVoiceClear,
}: CharacterPickerProps) {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const voiceInputRef = useRef<HTMLInputElement | null>(null);
  const secondaryVoiceInputRef = useRef<HTMLInputElement | null>(null);
  const [showSecondaryVoice, setShowSecondaryVoice] = useState(false);
  const [savedCharacters, setSavedCharacters] = useState<CharacterAssetView[] | null>(null);
  const [savedError, setSavedError] = useState<string | null>(null);

  const loadSaved = useCallback(async (signal?: AbortSignal) => {
    setSavedError(null);
    try {
      setSavedCharacters(await listCharacters(signal));
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') return;
      setSavedError(e instanceof Error ? e.message : 'โหลดตัวละครที่บันทึกไว้ไม่สำเร็จ');
    }
  }, []);

  useEffect(() => {
    if (mode !== 'saved') return;
    const controller = new AbortController();
    void loadSaved(controller.signal);
    return () => controller.abort();
  }, [mode, loadSaved]);

  function selectSaved(character: CharacterAssetView) {
    onSelectedCharacterChange?.({
      id: character.id,
      sourceUri: character.sourceUri,
      voiceAudioUri: character.voiceAudioUri || undefined,
    });
    onCharacterImageChange(character.sourceUri);
  }

  function handleFile(file: File | undefined) {
    if (!file) return;
    // Local preview only: the actual upload happens on Submit.
    const previewUrl = URL.createObjectURL(file);
    onCharacterImageChange(previewUrl);
    onCharacterFileSelected?.(file, previewUrl);
    if (fileInputRef.current) fileInputRef.current.value = '';
  }

  function handleVoiceFile(file: File | undefined) {
    if (!file) return;
    const previewUrl = URL.createObjectURL(file);
    onVoiceFileSelected?.(file, previewUrl);
    if (voiceInputRef.current) voiceInputRef.current.value = '';
  }

  function handleSecondaryVoiceFile(file: File | undefined) {
    if (!file) return;
    const previewUrl = URL.createObjectURL(file);
    onSecondaryVoiceFileSelected?.(file, previewUrl);
    setShowSecondaryVoice(true);
    if (secondaryVoiceInputRef.current) secondaryVoiceInputRef.current.value = '';
  }

  const voiceTitle =
    mode === 'none'
      ? 'เสียงอ้างอิงผู้บรรยาย (Off-Screen Voice)'
      : mode === 'upload'
        ? 'เสียงอ้างอิงของตัวละครนี้ (บันทึกเข้าคลังอัตโนมัติ)'
        : 'เสียงอ้างอิงของตัวละคร';

  return (
    <section className="ui-card sync-card" aria-label="ตัวละครและเสียงในวิดีโอ">
      <div>
        <h2 className="sync-card__title">ตัวละครและเสียง (Character &amp; Voice)</h2>
        <p className="sync-card__subtitle">
          เลือกให้ AI ออกแบบตัวละคร, ใช้คลิปบรรยายแบบไม่มีบุคคล หรือใช้รูปใบหน้าที่คุณมีสิทธิ์ใช้งาน
        </p>
      </div>

      <div className="character-picker" role="radiogroup" aria-label="เลือกแหล่งตัวละคร">
        {OPTIONS.map((option) => {
          const isSelected = mode === option.mode;
          return (
            <div
              key={option.mode}
              className={`character-option${isSelected ? ' selected' : ''}`}
              role="radio"
              aria-checked={isSelected}
              tabIndex={0}
              onClick={() => onModeChange(option.mode)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  onModeChange(option.mode);
                }
              }}
            >
              <span
                className={`character-option__icon${isSelected ? ' selected' : ''}`}
                aria-hidden="true"
              >
                <Icon name={option.icon} size={18} />
              </span>
              <div className="character-option__body">
                <div className="character-option__title">{option.title}</div>
                <div className="character-option__desc">{option.description}</div>

                {option.mode === 'upload' && mode === 'upload' && (
                  <div className="character-expand" onClick={(e) => e.stopPropagation()}>
                    <input
                      ref={fileInputRef}
                      type="file"
                      accept="image/jpeg,image/png,image/webp"
                      hidden
                      onChange={(e) => void handleFile(e.target.files?.[0])}
                    />
                    <div className="character-dropzone">
                      {characterImageUrl && (
                        <img
                          className="character-upload__thumb"
                          src={characterImageUrl}
                          alt="ตัวอย่างรูปใบหน้าที่เลือก"
                        />
                      )}
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => fileInputRef.current?.click()}
                      >
                        <Icon name="upload" size={14} />
                        {characterImageUrl ? 'เปลี่ยนรูปใบหน้า' : 'เลือกรูปใบหน้า (JPG/PNG/WebP)'}
                      </Button>
                    </div>
                    <div className="character-name-field">
                      <label htmlFor="character-upload-name" className="character-name-field__label">
                        ชื่อตัวละคร{' '}
                        <span className="sync-card__optional">
                          (ไม่บังคับ · บันทึกเข้าคลังอัตโนมัติ)
                        </span>
                      </label>
                      <input
                        id="character-upload-name"
                        type="text"
                        className="character-name-field__input"
                        maxLength={60}
                        placeholder="เช่น พรีเซนเตอร์ของฉัน (ว่างไว้จะตั้งชื่ออัตโนมัติ)"
                        value={characterName ?? ''}
                        onChange={(e) => onCharacterNameChange?.(e.target.value)}
                      />
                    </div>
                    <div className="character-privacy">
                      รูปใบหน้าและไฟล์เสียงของคุณจะถูกใช้เพื่อสร้างตัวละครในวิดีโอเท่านั้น:
                      ประมวลผลผ่านบริการสร้างวิดีโอ (provider), ไม่ใช้เพื่อการอื่น,
                      และคุณสามารถลบตัวละครนี้ได้ทุกเมื่อจากหน้า “ตัวละครของฉัน”
                    </div>
                    <label className="character-consent">
                      <input
                        type="checkbox"
                        checked={faceConsent}
                        onChange={(e) => onFaceConsentChange(e.target.checked)}
                      />
                      <span>
                        ฉันมีสิทธิ์ใช้รูปภาพและไฟล์เสียงนี้ (ถ้ามี) และยินยอมให้นำไปประมวลผลเพื่อสร้างตัวละคร
                        (Explicit Consent)
                      </span>
                    </label>
                  </div>
                )}

                {option.mode === 'saved' && mode === 'saved' && (
                  <div className="character-expand" onClick={(e) => e.stopPropagation()}>
                    {savedCharacters === null && !savedError && (
                      <LoadingState label="กำลังโหลดตัวละคร..." />
                    )}
                    {savedError && (
                      <p className="character-option__desc">
                        {savedError}{' '}
                        <button
                          type="button"
                          className="btn-text"
                          onClick={() => void loadSaved()}
                        >
                          ลองอีกครั้ง
                        </button>
                      </p>
                    )}
                    {savedCharacters !== null && savedCharacters.length === 0 && (
                      <p className="character-option__desc">
                        ยังไม่มีตัวละครที่บันทึกไว้ — ไปที่หน้า{' '}
                        <Link
                          to="/characters"
                          style={{ color: 'var(--color-primary)', fontWeight: 600 }}
                        >
                          ตัวละครของฉัน
                        </Link>{' '}
                        เพื่อเพิ่มตัวละคร
                      </p>
                    )}
                    {savedCharacters !== null && savedCharacters.length > 0 && (
                      <div className="character-saved-grid">
                        {savedCharacters.map((character) => {
                          const selected = selectedCharacterId === character.id;
                          return (
                            <button
                              key={character.id}
                              type="button"
                              className={`character-saved-item${selected ? ' selected' : ''}`}
                              aria-pressed={selected}
                              onClick={() => selectSaved(character)}
                            >
                              <img
                                className="character-upload__thumb"
                                src={character.sourceUri}
                                alt={`ตัวละคร ${character.name}`}
                                loading="lazy"
                              />
                              <span className="character-saved-item__name">
                                {character.name}
                              </span>
                              {character.voiceAudioUri && (
                                <span className="character-saved-item__voice-badge">
                                  <Icon name="mic" size={11} />
                                  มีเสียง
                                </span>
                              )}
                            </button>
                          );
                        })}
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>
          );
        })}
      </div>

      {onVoiceFileSelected && (
        <div className="voice-ref-box">
          <input
            ref={voiceInputRef}
            type="file"
            accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm"
            hidden
            onChange={(e) => handleVoiceFile(e.target.files?.[0])}
          />
          <div className="voice-ref-box__head">
            <span className="voice-ref-box__title">
              <Icon name="mic" size={15} />
              <span>{voiceTitle}</span>
            </span>
            <span className="sync-card__optional">(ไม่บังคับ)</span>
          </div>
          <p className="voice-ref-box__hint">
            แนะนำคลิปเสียงพูดชัดเจน 5–15 วินาที ไม่มีเพลงพื้นหลัง · หากเว้นว่าง AI จะวิเคราะห์และเลือกน้ำเสียงที่เหมาะกับคลิปให้อัตโนมัติ (ถ้ามีบทโต้ตอบ 2 คน เช่น ตัวละครคุยกับคนดู AI จะแยกน้ำเสียงให้ทั้ง 2 คน)
          </p>

          {voiceAudioUrl ? (
            <div className="voice-ref-box__preview">
              <audio controls src={voiceAudioUrl} aria-label="ตัวอย่างเสียงอ้างอิง" />
              <div className="row between" style={{ gap: 8, flexWrap: 'wrap' }}>
                <span className="muted small">
                  {hasNewVoiceFile
                    ? voiceFileName || 'ไฟล์เสียงที่เลือก'
                    : 'ใช้เสียงอ้างอิงที่บันทึกไว้กับตัวละครนี้'}
                </span>
                <div className="row" style={{ gap: 6 }}>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => voiceInputRef.current?.click()}
                  >
                    เปลี่ยนไฟล์เสียง
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => onVoiceClear?.()}>
                    ไม่ใช้เสียงอ้างอิง
                  </Button>
                </div>
              </div>
            </div>
          ) : (
            <Button
              variant="outline"
              size="sm"
              onClick={() => voiceInputRef.current?.click()}
            >
              <Icon name="mic" size={14} />
              {mode === 'none'
                ? 'อัปโหลดเสียงผู้บรรยาย (WAV/MP3/M4A)'
                : 'อัปโหลดเสียงอ้างอิง (WAV/MP3/M4A)'}
            </Button>
          )}

          {mode !== 'none' && onSecondaryVoiceFileSelected && (
            <div style={{ marginTop: 6, paddingTop: 8, borderTop: '1px dashed var(--color-border)' }}>
              <input
                ref={secondaryVoiceInputRef}
                type="file"
                accept="audio/*,.wav,.mp3,.m4a,.ogg,.webm"
                hidden
                onChange={(e) => handleSecondaryVoiceFile(e.target.files?.[0])}
              />
              {secondaryVoiceAudioUrl ? (
                <div className="voice-ref-box__preview">
                  <div className="voice-ref-box__head">
                    <span className="voice-ref-box__title" style={{ fontSize: 'var(--text-xs)' }}>
                      <Icon name="mic" size={13} />
                      <span>เสียงอ้างอิงคนที่ 2 / คนดูหลังกล้อง</span>
                    </span>
                  </div>
                  <audio
                    controls
                    src={secondaryVoiceAudioUrl}
                    aria-label="ตัวอย่างเสียงอ้างอิงคนที่ 2"
                  />
                  <div className="row between" style={{ gap: 8, flexWrap: 'wrap' }}>
                    <span className="muted small">
                      {secondaryVoiceFileName || 'ไฟล์เสียงคนที่ 2'}
                    </span>
                    <div className="row" style={{ gap: 6 }}>
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => secondaryVoiceInputRef.current?.click()}
                      >
                        เปลี่ยนไฟล์
                      </Button>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          onSecondaryVoiceClear?.();
                          setShowSecondaryVoice(false);
                        }}
                      >
                        ลบ
                      </Button>
                    </div>
                  </div>
                </div>
              ) : showSecondaryVoice ? (
                <div className="row" style={{ gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => secondaryVoiceInputRef.current?.click()}
                  >
                    <Icon name="mic" size={14} />
                    เลือกเสียงคนที่ 2 / คนดูหลังกล้อง
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setShowSecondaryVoice(false)}
                  >
                    ยกเลิก
                  </Button>
                </div>
              ) : (
                <button
                  type="button"
                  className="btn-text small"
                  onClick={() => setShowSecondaryVoice(true)}
                >
                  + เพิ่มเสียงอ้างอิงคนที่ 2 / คนดูหลังกล้อง (ไม่บังคับ)
                </button>
              )}
            </div>
          )}

          {(hasNewVoiceFile || hasNewSecondaryVoiceFile) && mode !== 'upload' && (
            <label className="character-consent" style={{ marginTop: 8 }}>
              <input
                type="checkbox"
                checked={voiceConsent}
                onChange={(e) => onVoiceConsentChange?.(e.target.checked)}
              />
              <span>
                ฉันมีสิทธิ์ใช้ไฟล์เสียงนี้ และยินยอมให้นำไปใช้เป็นเสียงอ้างอิงในการสร้างวิดีโอ
              </span>
            </label>
          )}
        </div>
      )}
    </section>
  );
}
