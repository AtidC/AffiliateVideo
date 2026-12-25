import { useEffect, useState } from 'react';
import { MAX_PROMPT_CHARS } from '../parser/happyWanPromptParser';
import { Button } from '../../../shared/ui';
import { Icon } from '../../../shared/ui';

interface RawPromptEditorProps {
  value: string;
  onSave: (nextPrompt: string) => void;
  saving: boolean;
}

const JUMP_TARGETS: Array<{ label: string; pattern: RegExp }> = [
  { label: 'Overview', pattern: /^\s*(?:\[OVERVIEW\]|#{1,4}\s+Overview)/im },
  { label: '@Images', pattern: /^\s*(?:\[REFERENCE MAPPING\]|#{1,4}\s+Reference Mapping)/im },
  { label: 'Shots', pattern: /^\s*(?:\[SHOT 1|#{1,4}\s+Shot 1)/im },
  { label: 'Negative', pattern: /^\s*(?:\[NEGATIVE PROMPT\]|#{1,4}\s+Negative Prompt)/im },
];

export function RawPromptEditor({ value, onSave, saving }: RawPromptEditorProps) {
  const [draft, setDraft] = useState(value);
  const dirty = draft !== value;
  const overLimit = draft.length > MAX_PROMPT_CHARS;

  useEffect(() => {
    setDraft(value);
  }, [value]);

  function jump(pattern: RegExp) {
    const match = draft.match(pattern);
    if (!match || match.index === undefined) return;
    const textarea = document.getElementById('raw-prompt-editor');
    if (textarea instanceof HTMLTextAreaElement) {
      textarea.focus();
      textarea.setSelectionRange(match.index, match.index);
      const before = draft.slice(0, match.index);
      const line = before.split('\n').length;
      textarea.scrollTop = Math.max(0, (line - 2) * 19);
    }
  }

  return (
    <div>
      <div className="studio-raw-jumps" aria-label="กระโดดไปยังหัวข้อ">
        {JUMP_TARGETS.map((target) => (
          <Button
            key={target.label}
            variant="outline"
            size="sm"
            onClick={() => jump(target.pattern)}
          >
            {target.label}
          </Button>
        ))}
      </div>
      <textarea
        id="raw-prompt-editor"
        className="studio-raw-editor"
        value={draft}
        spellCheck={false}
        onChange={(e) => setDraft(e.target.value)}
        aria-label="Raw Happy Wan Prompt"
      />
      <div className="row between" style={{ marginTop: 8 }}>
        <span className={`studio-char-counter${overLimit ? ' studio-char-counter--over' : ''}`}>
          {draft.length.toLocaleString('th-TH')} / {MAX_PROMPT_CHARS.toLocaleString('th-TH')}
        </span>
        <Button
          variant="primary"
          size="md"
          disabled={!dirty || overLimit || saving}
          onClick={() => onSave(draft)}
        >
          <Icon name="check" size={14} />
          บันทึก Raw Prompt
        </Button>
      </div>
    </div>
  );
}
