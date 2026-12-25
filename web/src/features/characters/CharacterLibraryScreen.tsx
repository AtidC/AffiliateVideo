import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiException } from '../../core/api/client';
import { Button } from '../../shared/ui';
import { EmptyState } from '../../shared/ui';
import { ErrorState } from '../../shared/ui';
import { Icon } from '../../shared/ui';
import { LoadingState } from '../../shared/ui';
import { uploadImageViaPresignedUrl } from '../product_input/uploadApi';
import {
  createCharacter,
  deleteCharacter,
  listCharacters,
  renameCharacter,
  type CharacterAssetView,
} from './charactersRepository';
import {
  CHARACTER_CONSENT_VERSION,
  validateCharacterCreate,
} from './characterValidation';

export function CharacterLibraryScreen() {
  const [characters, setCharacters] = useState<CharacterAssetView[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showModal, setShowModal] = useState(false);
  const abortRef = useRef<AbortController | null>(null);

  const load = useCallback(async () => {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setError(null);
    try {
      setCharacters(await listCharacters(controller.signal));
    } catch (e) {
      if (e instanceof DOMException && e.name === 'AbortError') return;
      setError(e instanceof ApiException ? e.message : 'โหลดตัวละครไม่สำเร็จ');
    }
  }, []);

  useEffect(() => {
    void load();
    return () => abortRef.current?.abort();
  }, [load]);

  async function handleDelete(id: string) {
    try {
      await deleteCharacter(id);
      setCharacters((prev) => (prev ? prev.filter((c) => c.id !== id) : prev));
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'ลบตัวละครไม่สำเร็จ');
    }
  }

  async function handleRename(id: string, currentName: string) {
    const name = window.prompt('ชื่อตัวละครใหม่', currentName);
    if (name === null || name.trim().length === 0) return;
    try {
      const updated = await renameCharacter(id, name.trim());
      setCharacters((prev) =>
        prev ? prev.map((c) => (c.id === id ? updated : c)) : prev,
      );
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'เปลี่ยนชื่อตัวละครไม่สำเร็จ');
    }
  }

  return (
    <>
      <div className="app-bar">
        <h1>ตัวละครของฉัน</h1>
        <Button variant="primary" size="sm" onClick={() => setShowModal(true)}>
          <Icon name="plusCircle" size={14} />
          + เพิ่มตัวละคร
        </Button>
      </div>
      <div className="app-content">
        {characters === null && !error && <LoadingState label="กำลังโหลดตัวละคร..." />}
        {error && (
          <ErrorState
            title="โหลดตัวละครไม่สำเร็จ"
            description={error}
            onRetry={() => void load()}
          />
        )}
        {characters !== null && !error && characters.length === 0 && (
          <EmptyState
            title="ยังไม่มี Character ที่บันทึกไว้"
            description="อัปโหลดรูปใบหน้าเพื่อสร้างตัวละคร (คลังนี้เก็บเฉพาะ Character เท่านั้น)"
            action={
              <Button variant="primary" onClick={() => setShowModal(true)}>
                + เพิ่มตัวละคร
              </Button>
            }
          />
        )}
        {characters !== null && !error && characters.length > 0 && (
          <div className="character-grid">
            {characters.map((character) => (
              <div className="card" key={character.id}>
                <img
                  className="character-card__thumb"
                  src={character.sourceUri}
                  alt={`ตัวละคร ${character.name}`}
                  loading="lazy"
                />
                <div style={{ marginTop: 8, fontWeight: 600 }}>{character.name}</div>
                <div className="muted small">
                  สร้างเมื่อ <span className="tabular-nums">{new Date(character.createdAt).toLocaleDateString('th-TH')}</span>
                </div>
                <div className="row" style={{ marginTop: 10, gap: 8 }}>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => void handleRename(character.id, character.name)}
                  >
                    <Icon name="edit" size={14} />
                    เปลี่ยนชื่อ
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      if (window.confirm('ยืนยันการลบตัวละครนี้? ไฟล์ต้นฉบับจะถูกลบถาวร')) {
                        void handleDelete(character.id);
                      }
                    }}
                  >
                    ลบ
                  </Button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {showModal && (
        <CreateCharacterModal
          onClose={() => setShowModal(false)}
          onCreated={(created) => {
            setCharacters((prev) => [created, ...(prev ?? [])]);
            setShowModal(false);
          }}
        />
      )}
    </>
  );
}

function CreateCharacterModal(props: {
  onClose: () => void;
  onCreated: (created: CharacterAssetView) => void;
}) {
  const { onClose, onCreated } = props;
  const [name, setName] = useState('');
  const [sourceUri, setSourceUri] = useState('');
  const [consentAccepted, setConsentAccepted] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  async function handleFile(file: File | undefined) {
    if (!file) return;
    setError(null);
    setUploading(true);
    try {
      setSourceUri(await uploadImageViaPresignedUrl(file, file.type || 'image/jpeg'));
    } catch (e) {
      setError(e instanceof Error ? e.message : 'อัปโหลดรูปไม่สำเร็จ');
    } finally {
      setUploading(false);
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  }

  async function handleSave() {
    const validationError = validateCharacterCreate({ name, sourceUri, consentAccepted });
    if (validationError !== null) {
      setError(validationError);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      onCreated(
        await createCharacter({
          name: name.trim(),
          sourceUri,
          consentAccepted,
          consentVersion: CHARACTER_CONSENT_VERSION,
        }),
      );
    } catch (e) {
      setError(e instanceof ApiException ? e.message : 'บันทึกตัวละครไม่สำเร็จ');
    } finally {
      setSaving(false);
    }
  }

  return (
    <div
      className="cropper-overlay"
      role="dialog"
      aria-modal="true"
      aria-label="เพิ่มตัวละครใหม่"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="cropper-card">
        <div className="row between">
          <strong>+ เพิ่มตัวละครใหม่</strong>
          <button type="button" className="ui-banner__dismiss" aria-label="ปิดหน้าต่าง" onClick={onClose}>
            <Icon name="x" size={16} />
          </button>
        </div>

        <label style={{ display: 'flex', flexDirection: 'column', gap: 4, marginTop: 12, fontSize: 12, fontWeight: 600, color: 'var(--color-text-secondary)' }}>
          ชื่อตัวละคร
          <input
            className="text-field"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="เช่น พรีเซนเตอร์สาวลุคธรรมชาติ"
          />
        </label>

        <div className="character-upload" style={{ marginTop: 12 }}>
          <input
            ref={fileInputRef}
            type="file"
            accept="image/jpeg,image/png,image/webp"
            hidden
            onChange={(e) => void handleFile(e.target.files?.[0])}
          />
          {sourceUri && (
            <img className="character-upload__thumb" src={sourceUri} alt="ตัวอย่างรูปใบหน้า" />
          )}
          <Button variant="outline" size="sm" loading={uploading} onClick={() => fileInputRef.current?.click()}>
            <Icon name="upload" size={14} />
            {sourceUri ? 'เปลี่ยนรูปใบหน้า' : 'เลือกรูปใบหน้า'}
          </Button>
        </div>

        <div className="character-privacy">
          รูปใบหน้าของคุณจะถูกใช้เพื่อสร้างตัวละครในวิดีโอเท่านั้น: ประมวลผลผ่านบริการสร้างวิดีโอ
          (provider), ไม่ใช้เพื่อการอื่น, และคุณสามารถลบตัวละครนี้ได้ทุกเมื่อจากหน้านี้
        </div>

        <label className="character-consent">
          <input
            type="checkbox"
            checked={consentAccepted}
            onChange={(e) => setConsentAccepted(e.target.checked)}
          />
          <span>
            ฉันมีสิทธิ์ใช้รูปภาพนี้ และยินยอมให้นำไปประมวลผลเพื่อสร้างตัวละคร (Explicit Consent)
          </span>
        </label>

        {error && (
          <div className="cropper-error" role="alert">
            {error}
          </div>
        )}

        <div className="row" style={{ marginTop: 16, justifyContent: 'flex-end' }}>
          <Button variant="ghost" onClick={onClose}>
            ยกเลิก
          </Button>
          <Button variant="primary" loading={saving} onClick={() => void handleSave()}>
            บันทึกตัวละคร
          </Button>
        </div>
      </div>
    </div>
  );
}
