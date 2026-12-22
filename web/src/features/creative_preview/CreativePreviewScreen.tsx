import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatSatang } from '../../core/utils/money';
import { approvePlan } from './creativeRepository';
import { totalSeconds } from './creativePlan';
import { useCreativePreview } from './CreativePreviewContext';

interface EditTarget {
  key: string;
  title: string;
  initial: string;
}

export function CreativePreviewScreen() {
  const navigate = useNavigate();
  const preview = useCreativePreview();
  const { plan } = preview;
  const [editTarget, setEditTarget] = useState<EditTarget | null>(null);
  const [draft, setDraft] = useState('');

  function openEditor(key: string, title: string, initial: string) {
    setEditTarget({ key, title, initial });
    setDraft(initial);
  }

  async function saveEdit() {
    if (!editTarget) return;
    const value = draft.trim();
    setEditTarget(null);
    if (value.length > 0) {
      await preview.editComponent(editTarget.key, value);
    }
  }

  async function confirmGenerate() {
    if (plan.projectId.length > 0) {
      try {
        await approvePlan(plan.projectId);
      } catch {
        // Approval is retried by the backend flow; keep going.
      }
    }
    navigate('/progress');
  }

  return (
    <>
      <div className="app-bar">
        <button
          type="button"
          className="icon-button"
          onClick={() => navigate(-1)}
          aria-label="ย้อนกลับ"
        >
          ←
        </button>
        <h1>Creative Preview</h1>
      </div>
      <div className="app-content">
        <div className="row" style={{ marginBottom: 16 }}>
          <div
            style={{
              width: 40,
              height: 40,
              borderRadius: '50%',
              background: 'var(--primary-soft)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              fontSize: 18,
            }}
          >
            ✦
          </div>
          <div style={{ flex: 1, minWidth: 0 }}>
            <div className="muted" style={{ fontSize: 11 }}>
              REVISION {String(preview.revision).padStart(2, '0')}
            </div>
            <div style={{ fontWeight: 700 }}>{plan.productTitle}</div>
          </div>
          {preview.canUndo && (
            <button
              type="button"
              className="icon-button"
              data-testid="undoButton"
              title="ย้อนกลับ"
              onClick={preview.undo}
            >
              ↶
            </button>
          )}
          <span className="chip static">ร่าง</span>
        </div>

        <h2 style={{ fontSize: 22, fontWeight: 700, margin: '0 0 4px' }}>
          นี่คือไอเดียที่ AI คิดให้คุณ
        </h2>
        <p className="muted" style={{ margin: '0 0 16px' }}>
          ตรวจดูภาพรวมก่อน หากไม่ชอบส่วนไหน กดแก้เฉพาะส่วนนั้นได้เลย
        </p>

        <div className="editable-grid">
          <EditableCard
            title="Creative Concept"
            body={plan.concept}
            onEdit={() => openEditor('concept', 'Creative Concept', plan.concept)}
          />
          <EditableCard
            title="กลุ่มเป้าหมาย"
            body={plan.audience}
            onEdit={() => openEditor('audience', 'กลุ่มเป้าหมาย', plan.audience)}
          />
          <EditableCard
            title="ตัวละครหลัก"
            body={plan.character}
            onEdit={() => openEditor('character', 'ตัวละครหลัก', plan.character)}
          />
          <EditableCard
            title="Visual Direction"
            body={plan.visualDirection}
            onEdit={() =>
              openEditor('visual', 'Visual Direction', plan.visualDirection)
            }
          />
          <EditableCard
            title="Hook & Script"
            body={`${plan.hook}\n${plan.script}`}
            onEdit={() => openEditor('script', 'Hook & Script', plan.script)}
          />
          <EditableCard
            title="Audio Direction"
            body={plan.audio}
            onEdit={() => openEditor('audio', 'Audio Direction', plan.audio)}
          />
        </div>

        <div className="row between" style={{ margin: '16px 0 8px' }}>
          <strong>Storyboard · {plan.scenes.length} Scenes</strong>
          <span className="muted small">รวม {totalSeconds(plan)} วินาที</span>
        </div>

        <div className="scene-grid">
          {plan.scenes.map((scene) => (
            <div className="card tight" key={scene.id}>
              <div className="row between">
                <span className="chip static">
                  {scene.id.toUpperCase()} · {scene.purpose}
                </span>
                <span className="muted small">{scene.durationSeconds} sec</span>
              </div>
              <div style={{ marginTop: 6 }}>{scene.visualAction}</div>
              <div className="muted small" style={{ marginTop: 6 }}>
                Camera: {scene.camera}
              </div>
              <div className="muted small">Voice: {scene.voiceover}</div>
            </div>
          ))}
        </div>

        <div className="card tight soft" style={{ marginTop: 12 }}>
          <div style={{ fontWeight: 700 }}>ทำไม AI ถึงเลือกไอเดียนี้?</div>
          <div style={{ fontSize: 13, marginTop: 6 }}>{plan.rationale}</div>
        </div>

        {(plan.facts.length > 0 || plan.unknowns.length > 0) && (
          <div className="card tight">
            <div style={{ fontWeight: 700 }}>ข้อมูลสินค้าที่ตรวจสอบได้</div>
            <div style={{ marginTop: 6 }}>
              {plan.facts.map((fact, i) => (
                <div key={i} style={{ fontSize: 13 }}>
                  • {fact}
                </div>
              ))}
            </div>
            {plan.unknowns.length > 0 && (
              <div className="muted small" style={{ marginTop: 8 }}>
                ยังไม่ทราบ: {plan.unknowns.join(', ')}
              </div>
            )}
          </div>
        )}

        <div style={{ marginTop: 16 }}>
          <strong>Planned Reference Inputs</strong>
          <div className="muted small" style={{ marginTop: 4 }}>
            ภาพสินค้าที่ดึงจากหน้าเว็บ (ถ้ามี) และรูป Character ที่คุณอัปโหลด (ถ้ามี) — v1 ไม่มีการสร้างภาพ
          </div>
        </div>

        <div className="card" style={{ marginTop: 16 }}>
          <div className="row between">
            <strong>ประมาณการค่าใช้จ่าย</strong>
            <strong>{formatSatang(plan.estimatedCostSatang)}</strong>
          </div>
          <hr style={{ border: 'none', borderTop: '1px solid var(--border)', margin: '16px 0' }} />
          <div className="row between">
            <span>Wallet balance</span>
            <span>{formatSatang(preview.walletSatang)}</span>
          </div>
          <div className="row between" style={{ marginTop: 6 }}>
            <span>คงเหลือหลังทำรายการ (ประมาณ)</span>
            <span>{formatSatang(preview.remainingSatang)}</span>
          </div>
        </div>
      </div>

      <div className="bottom-action">
        <div className="bottom-action-inner">
          <button
            type="button"
            className="btn btn-primary"
            data-testid="confirmGenerateButton"
            disabled={!preview.canAfford}
            onClick={() => void confirmGenerate()}
          >
            ยืนยันและเริ่ม Generate
          </button>
        </div>
      </div>

      {editTarget && (
        <div className="modal-backdrop" onClick={() => setEditTarget(null)}>
          <div className="modal-sheet" onClick={(e) => e.stopPropagation()}>
            <div style={{ fontWeight: 700, marginBottom: 12 }}>
              แก้ไข: {editTarget.title}
            </div>
            <textarea
              className="text-field"
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              rows={4}
            />
            <div className="row" style={{ marginTop: 12 }}>
              <button
                type="button"
                className="btn btn-outline"
                style={{ flex: 1 }}
                onClick={() => setEditTarget(null)}
              >
                ยกเลิก
              </button>
              <button
                type="button"
                className="btn btn-primary"
                style={{ flex: 1 }}
                onClick={() => void saveEdit()}
              >
                บันทึกเวอร์ชันใหม่
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}

function EditableCard(props: {
  title: string;
  body: string;
  onEdit: () => void;
}) {
  return (
    <div className="card tight">
      <div className="row between">
        <strong>{props.title}</strong>
        <button type="button" className="btn-text" onClick={props.onEdit}>
          แก้ไข
        </button>
      </div>
      <div style={{ whiteSpace: 'pre-line' }}>{props.body}</div>
    </div>
  );
}
