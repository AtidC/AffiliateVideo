import { useState } from 'react';
import type { ParsedShot } from '../parser/happyWanPromptParser';
import { Button, Icon } from '../../../shared/ui';

interface ShotTimelineProps {
  shots: ParsedShot[];
  onSaveShot: (
    shotIndex: number,
    patch: { action?: string; dialogue?: string; camera?: string },
  ) => void;
}

export function ShotTimeline({ shots, onSaveShot }: ShotTimelineProps) {
  return (
    <div className="studio-shot-list" aria-label="Shot-by-shot timeline">
      {shots.map((shot) => (
        <ShotCard key={shot.index} shot={shot} onSaveShot={onSaveShot} />
      ))}
    </div>
  );
}

function ShotCard({
  shot,
  onSaveShot,
}: {
  shot: ParsedShot;
  onSaveShot: ShotTimelineProps['onSaveShot'];
}) {
  const [editing, setEditing] = useState(false);
  const [action, setAction] = useState(shot.action);
  const [dialogue, setDialogue] = useState(shot.dialogue);
  const [camera, setCamera] = useState(shot.camera);

  const trimmedDialogue = shot.dialogue.trim();
  const isSilent =
    trimmedDialogue.length === 0 ||
    trimmedDialogue.startsWith('(เงียบ') ||
    trimmedDialogue.toLowerCase() === 'none';

  function save() {
    onSaveShot(shot.index, {
      action: action.trim() || undefined,
      dialogue: dialogue.trim() || undefined,
      camera: camera.trim() || undefined,
    });
    setEditing(false);
  }

  return (
    <article className={`studio-shot${editing ? ' studio-shot--editing' : ''}`}>
      <div className="studio-shot__header">
        <div className="studio-shot__header-left">
          <span className="studio-shot__badge">Shot {shot.index}</span>
          {shot.range && <span className="studio-shot__range">{shot.range}</span>}
          {shot.tag && <span className="studio-shot__tag">{shot.tag}</span>}
        </div>
        {!editing && (
          <button
            type="button"
            className="studio-shot__edit-btn"
            onClick={() => {
              setAction(shot.action);
              setDialogue(shot.dialogue);
              setCamera(shot.camera);
              setEditing(true);
            }}
          >
            <Icon name="edit" size={14} />
            <span>แก้ไขช็อตนี้</span>
          </button>
        )}
      </div>

      {editing ? (
        <div className="studio-shot-editor">
          <label>
            บทพูดภาษาไทย (Dialogue)
            <textarea
              value={dialogue}
              rows={2}
              onChange={(e) => setDialogue(e.target.value)}
            />
          </label>
          <label>
            ภาพและการกระทำ (Visual Action)
            <textarea
              value={action}
              rows={2}
              onChange={(e) => setAction(e.target.value)}
            />
          </label>
          <label>
            มุมกล้องและแสง (Camera)
            <input value={camera} onChange={(e) => setCamera(e.target.value)} />
          </label>
          <div className="studio-shot-editor__actions">
            <Button variant="outline" size="sm" onClick={() => setEditing(false)}>
              ยกเลิก
            </Button>
            <Button variant="primary" size="sm" onClick={save}>
              บันทึกช็อตนี้
            </Button>
          </div>
        </div>
      ) : (
        <>
          {trimmedDialogue.length > 0 && (
            <div
              className={`studio-shot__dialogue${isSilent ? ' studio-shot__dialogue--silent' : ''}`}
            >
              <div className="studio-shot__dialogue-label">
                {isSilent
                  ? 'เสียงในฉาก (ไม่มีบทพูด — Action–Speech Safe)'
                  : 'บทพูดภาษาไทย (Thai Dialogue)'}
              </div>
              <div className="studio-shot__dialogue-text">
                {isSilent ? trimmedDialogue : `“${trimmedDialogue}”`}
              </div>
            </div>
          )}

          <div className="studio-shot__meta-grid">
            {shot.action && (
              <div className="studio-shot__meta-item studio-shot__meta-item--full">
                <span className="studio-shot__row-label">ภาพ/แอ็กชัน:</span>{' '}
                <span>{shot.action}</span>
              </div>
            )}
            {shot.camera && (
              <div className="studio-shot__meta-item">
                <span className="studio-shot__row-label">มุมกล้อง:</span>{' '}
                <span>{shot.camera}</span>
              </div>
            )}
            {shot.audio && (
              <div className="studio-shot__meta-item">
                <span className="studio-shot__row-label">เสียง:</span>{' '}
                <span>{shot.audio}</span>
              </div>
            )}
          </div>
        </>
      )}
    </article>
  );
}
