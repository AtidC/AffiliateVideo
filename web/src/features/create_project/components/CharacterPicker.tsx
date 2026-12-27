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
  onSelectedCharacterChange?: (char: { id: string; sourceUri: string } | null) => void;
  onCharacterFileSelected?: (file: File, previewUrl: string) => void;
  characterName?: string;
  onCharacterNameChange?: (name: string) => void;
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
}: CharacterPickerProps) {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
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
    onSelectedCharacterChange?.({ id: character.id, sourceUri: character.sourceUri });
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

  return (
    <section className="ui-card sync-card" aria-label="ตัวละครในวิดีโอ">
      <div>
        <h2 className="sync-card__title">ตัวละครในวิดีโอ (Character)</h2>
        <p className="sync-card__subtitle">
          เลือกให้ AI ออกแบบให้ หรือใช้รูปใบหน้าที่คุณมีสิทธิ์ใช้งาน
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
                      รูปใบหน้าของคุณจะถูกใช้เพื่อสร้างตัวละครในวิดีโอเท่านั้น:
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
                        ฉันมีสิทธิ์ใช้รูปภาพนี้ และยินยอมให้นำไปประมวลผลเพื่อสร้างตัวละคร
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
    </section>
  );
}
