import type { ShotBeat, StoryboardScene } from '../videoPromptPlan';

export const MAX_PROMPT_CHARS = 25000;
export const MAX_PRODUCT_IMAGES = 10;
export const MAX_TOTAL_IMAGES = 50;

export interface ParsedRefMapping {
  code: string;
  role: string;
  retain: string;
  ignore: string;
}

export interface ParsedShot {
  index: number;
  label: string;
  range: string;
  tag: string;
  startSec: number;
  endSec: number;
  framing: string;
  action: string;
  camera: string;
  dialogue: string;
  audio: string;
  beats?: ShotBeat[];
  rawBlock: string;
}

export interface ParsedHappyWanPrompt {
  parsedOk: boolean;
  overview: string;
  sceneAndSubject: string;
  refMappings: ParsedRefMapping[];
  shots: ParsedShot[];
  guardrailsRaw: string;
  negativePrompt: string;
  rawText: string;
}

interface Section {
  title: string;
  body: string;
}

const SECTION_ALIASES: Array<{ match: RegExp; key: string }> = [
  { match: /^overview$/i, key: 'overview' },
  { match: /^creative summary/i, key: 'overview' },
  { match: /^reference mapping/i, key: 'refMapping' },
  { match: /^overall setup/i, key: 'overallSetup' },
  { match: /^characters\s*&\s*voices/i, key: 'overallSetup' },
  { match: /^object & physics locks?/i, key: 'physicsLocks' },
  { match: /^action[-–]speech (separation )?lock/i, key: 'actionSpeechLock' },
  { match: /^negative prompt/i, key: 'negativePrompt' },
];

function splitSections(raw: string): Section[] {
  const lines = raw.split('\n');
  const sections: Section[] = [];
  let current: Section | null = null;
  for (const line of lines) {
    const heading = parseHeading(line);
    if (heading !== null) {
      if (current) sections.push(current);
      current = { title: heading, body: '' };
      continue;
    }
    if (current) current.body += (current.body.length > 0 ? '\n' : '') + line;
  }
  if (current) sections.push(current);
  return sections;
}

/// Recognizes `[TITLE]`, `## TITLE`, `# TITLE`, `**TITLE:**` and bare
/// `TITLE:` headings used by the Happy Wan prompt templates.
function parseHeading(line: string): string | null {
  const bracket = line.match(/^\s*\[([^\]]+)\]\s*$/);
  if (bracket) return bracket[1].trim();
  const md = line.match(/^\s*#{1,4}\s+(.+?)\s*$/);
  if (md) return md[1].trim();
  const bold = line.match(/^\s*\*\*(.+?):?\*\*\s*$/);
  if (bold) return bold[1].trim();
  const colon = line.match(/^\s*([A-Z][A-Za-z0-9 &–\-/]{2,60}):\s*$/);
  if (colon) return colon[1].trim();
  return null;
}

function classify(title: string): string | null {
  for (const alias of SECTION_ALIASES) {
    if (alias.match.test(title)) return alias.key;
  }
  return null;
}

const SHOT_HEADING = /^\s*(?:\[\s*|#{1,4}\s+)?\s*Shot\s+(\d+)\s*(?:\(([^)\]]+)\))?\s*(?:[—–-]\s*)?([A-Za-z0-9 /&+]+?)?\s*\]?\s*:?\s*(.*)$/i;

function parseShotHeading(line: string): {
  index: number;
  range: string;
  tag: string;
} | null {
  const m = line.match(SHOT_HEADING);
  if (!m) return null;
  const range = (m[2] ?? '').trim();
  // The lazy tag group can stop right before a trailing "OOK]" tail when the
  // bracket format is used; merge both captures and strip bracket remnants.
  const merged = `${(m[3] ?? '').trim()}${(m[4] ?? '').trim()}`.replace(/\]+$/, '').trim();
  const tag = merged;
  // A bare "Shot N:" line (no range and no tag) is too ambiguous to treat as
  // a shot heading; require at least one of range/tag.
  if (range.length === 0 && tag.length === 0) return null;
  return {
    index: Number(m[1]),
    range,
    tag,
  };
}

function parseRange(range: string): { startSec: number; endSec: number } {
  const m = range.match(/([\d.]+)\s*[–—-]\s*([\d.]+)/);
  if (!m) return { startSec: NaN, endSec: NaN };
  return { startSec: Number(m[1]), endSec: Number(m[2]) };
}

function field(body: string, label: RegExp): string {
  const m = body.match(label);
  return m ? m[1].trim() : '';
}

const LEGACY_SHOT_FIELD_RE = /^\s*[-*•]?\s*(?:Framing|Visual\s+Action|Action|Camera|Dialogue|Thai\s+dialogue|Voiceover|Audio)\s*:/i;
const ENDING_LINE_RE = /^\s*[-*•]?\s*Ending\s*:/i;
const BEAT_PREFIX_RE = /^\s*Beat\s*:\s*/i;
const BEAT_LINE_RE = /^([^()":“”]{1,60}?)(?:\s*\(([^)]{0,120})\))?\s*:\s*["“](.+)["”]\s*$/;
const NON_SPEAKER_KEYS = new Set([
  'role',
  'retain',
  'ignore',
  'framing',
  'action',
  'visual action',
  'camera',
  'dialogue',
  'thai dialogue',
  'voiceover',
  'audio',
  'ending',
  'note',
]);

function parseChronologicalBeatLine(rawContent: string): ShotBeat {
  const content = rawContent.replace(BEAT_PREFIX_RE, '').trim();
  const match = BEAT_LINE_RE.exec(content);
  if (match) {
    const speaker = match[1].trim();
    if (!NON_SPEAKER_KEYS.has(speaker.toLowerCase())) {
      const meta = (match[2] ?? '').trim();
      const text = match[3].trim();
      let mode: 'synced' | 'offscreen' | 'vo' | 'inner_monologue' = 'synced';
      const deliveryParts: string[] = [];

      if (meta.length > 0) {
        for (const token of meta.split(',')) {
          const part = token.trim();
          if (!part) continue;
          if (/^inner\s*monologue$/i.test(part)) {
            mode = 'inner_monologue';
          } else if (/^no\s*lip[-\s]?sync$/i.test(part)) {
            continue;
          } else if (/^(?:vo|voice\s*over)$/i.test(part)) {
            mode = 'vo';
          } else if (/^over\s*visuals?$/i.test(part)) {
            continue;
          } else if (/^off[-\s]?screen$/i.test(part)) {
            mode = 'offscreen';
          } else {
            deliveryParts.push(part);
          }
        }
      }

      const delivery = deliveryParts.join(', ');
      return {
        type: 'line',
        speaker,
        mode,
        ...(delivery ? { delivery } : {}),
        text,
      };
    }
  }
  return { type: 'direction', text: content };
}

function parseChronologicalBeats(body: string): ShotBeat[] {
  const beats: ShotBeat[] = [];
  for (const line of body.split('\n')) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    if (ENDING_LINE_RE.test(trimmed)) continue;
    if (LEGACY_SHOT_FIELD_RE.test(trimmed)) continue;
    const stripped = trimmed.replace(/^[-*•]\s*/, '').trim();
    if (!stripped) continue;
    beats.push(parseChronologicalBeatLine(stripped));
  }
  return beats;
}

function parseShotBlock(index: number, label: string, range: string, tag: string, body: string): ParsedShot {
  const { startSec, endSec } = parseRange(range);
  const beats = parseChronologicalBeats(body);
  return {
    index,
    label,
    range,
    tag,
    startSec,
    endSec,
    framing: field(body, /^\s*[-*•]?\s*Framing\s*:\s*(.+)$/im),
    action: field(body, /^\s*[-*•]?\s*(?:Visual\s+)?Action\s*:\s*(.+)$/im),
    camera: field(body, /^\s*[-*•]?\s*Camera\s*:\s*(.+)$/im),
    dialogue: field(body, /^\s*[-*•]?\s*(?:Dialogue|Thai dialogue|Voiceover)\s*:\s*(.+)$/im),
    audio: field(body, /^\s*[-*•]?\s*Audio\s*:\s*(.+)$/im),
    ...(beats.length > 0 ? { beats } : {}),
    rawBlock: body,
  };
}

function parseRefMappings(body: string): ParsedRefMapping[] {
  const mappings: ParsedRefMapping[] = [];
  const blocks = body.split(/\n(?=\s*[-*•]?\s*@(?:Image|Video|Audio)\d+)/i);
  for (const block of blocks) {
    const codeMatch = block.match(/@(Image|Video|Audio)(\d+)/i);
    if (!codeMatch) continue;
    const prefix =
      codeMatch[1].toLowerCase() === 'video'
        ? '@Video'
        : codeMatch[1].toLowerCase() === 'audio'
          ? '@Audio'
          : '@Image';
    const code = `${prefix}${codeMatch[2]}`;
    const role = field(block, /^\s*[-*•]?\s*(?:Role|Subject)\s*:\s*(.+)$/im);
    const retain = field(block, /^\s*[-*•]?\s*(?:Retain|Keep)\s*:\s*(.+)$/im);
    const ignore = field(block, /^\s*[-*•]?\s*(?:Ignore|Adjust)\s*:\s*(.+)$/im);
    mappings.push({ code, role, retain, ignore });
  }
  return mappings;
}

/**
 * Parses a Happy Wan video prompt into structured sections. Supports both
 * bracket headings (`[OVERVIEW]`, `[SHOT 1 (0.0–4.5s) — HOOK]`) and Markdown
 * headings from System Prompt v2. Never throws: when no shot can be parsed
 * the result carries `parsedOk: false` and the untouched `rawText`.
 */
export function parseHappyWanPrompt(raw: string): ParsedHappyWanPrompt {
  const sections = splitSections(raw);
  const byKey = new Map<string, string>();
  const shotBodies: Array<{ index: number; range: string; tag: string; body: string }> = [];

  for (const section of sections) {
    const shot = parseShotHeading(section.title);
    if (shot) {
      shotBodies.push({ ...shot, body: section.body });
      continue;
    }
    const key = classify(section.title);
    if (key && !byKey.has(key)) byKey.set(key, section.body);
  }

  const shots = shotBodies
    .sort((a, b) => a.index - b.index)
    .map((s) => parseShotBlock(s.index, `Shot ${s.index}`, s.range, s.tag, s.body));

  const parsedOk = shots.length > 0;
  const physicsLocks = byKey.get('physicsLocks') ?? '';
  const actionSpeechLock = byKey.get('actionSpeechLock') ?? '';
  const guardrails = [physicsLocks, actionSpeechLock]
    .filter((part) => part.trim().length > 0)
    .join('\n\n');

  return {
    parsedOk,
    overview: byKey.get('overview') ?? '',
    sceneAndSubject: byKey.get('overallSetup') ?? '',
    refMappings: parseRefMappings(byKey.get('refMapping') ?? ''),
    shots,
    guardrailsRaw: guardrails,
    negativePrompt: byKey.get('negativePrompt') ?? '',
    rawText: raw,
  };
}

/**
 * Synthesizes Shot-by-Shot Timeline cards from structured `plan.scenes` when
 * the provider's `videoPrompt` does not use explicit `[SHOT N]` headings, so
 * real LLM outputs still open in the creator-friendly Structured View.
 */
export function buildShotsFromScenes(
  scenes: StoryboardScene[],
  fallbackAudio = '',
): ParsedShot[] {
  let cursor = 0;
  return scenes.map((scene, idx) => {
    const duration =
      Number.isFinite(scene.durationSeconds) && scene.durationSeconds > 0
        ? scene.durationSeconds
        : 5;
    const startSec = cursor;
    const endSec = cursor + duration;
    cursor = endSec;
    return {
      index: idx + 1,
      label: `Shot ${idx + 1}`,
      range: `${startSec.toFixed(1)}–${endSec.toFixed(1)}s`,
      tag: scene.purpose.trim(),
      startSec,
      endSec,
      framing: '',
      action: scene.visualAction.trim(),
      camera: scene.camera.trim(),
      dialogue: scene.voiceover.trim(),
      audio: fallbackAudio.trim(),
      rawBlock: scene.r2vPrompt.trim() || scene.visualAction.trim(),
    };
  });
}

/**
 * Rewrites the Action / Dialogue / Camera lines inside one shot block while
 * preserving every other shot and section byte-for-byte. When the raw prompt
 * does not yet contain a matching `[SHOT N]` heading (e.g. scene-derived shot),
 * appends a structured `[SHOT N]` block so the edit is never silently lost.
 */
export function updateShotInPrompt(
  raw: string,
  shotIndex: number,
  patch: { action?: string; dialogue?: string; camera?: string },
): string {
  const lines = raw.split('\n');
  let inTarget = false;
  let foundTarget = false;
  let foundAnyShot = false;
  const out: string[] = [];

  for (const line of lines) {
    const heading = parseHeading(line);
    const shot = heading === null ? null : parseShotHeading(heading);
    if (shot) {
      foundAnyShot = true;
      inTarget = shot.index === shotIndex;
      if (inTarget) foundTarget = true;
      out.push(line);
      continue;
    }
    if (heading !== null) {
      inTarget = false;
      out.push(line);
      continue;
    }
    if (!inTarget) {
      out.push(line);
      continue;
    }
    const isField = /^\s*[-*•]?\s*(Framing|Visual Action|Action|Camera|Dialogue|Thai dialogue|Voiceover|Audio)\s*:/i.test(line);
    if (!isField) {
      out.push(line);
      continue;
    }
    const trimmed = line.trimStart();
    const indent = line.match(/^\s*/)?.[0] ?? '';
    const bullet = trimmed.startsWith('-')
      ? '- '
      : trimmed.startsWith('*')
        ? '* '
        : '';
    if (patch.action !== undefined && /^\s*[-*•]?\s*(Visual Action|Action)\s*:/i.test(line)) {
      out.push(`${indent}${bullet}Action: ${patch.action}`);
      continue;
    }
    if (patch.dialogue !== undefined && /^\s*[-*•]?\s*(Dialogue|Thai dialogue|Voiceover)\s*:/i.test(line)) {
      out.push(`${indent}${bullet}Dialogue: ${patch.dialogue}`);
      continue;
    }
    if (patch.camera !== undefined && /^\s*[-*•]?\s*Camera\s*:/i.test(line)) {
      out.push(`${indent}${bullet}Camera: ${patch.camera}`);
      continue;
    }
    out.push(line);
  }

  // Only append when the prompt had no structured [SHOT N] headings at all
  // (e.g. shots synthesized from plan.scenes); otherwise preserve unknown index no-op.
  if (!foundTarget && !foundAnyShot) {
    const block: string[] = [`[SHOT ${shotIndex} — EDITED]`];
    if (patch.action !== undefined) block.push(`Action: ${patch.action}`);
    if (patch.camera !== undefined) block.push(`Camera: ${patch.camera}`);
    if (patch.dialogue !== undefined) block.push(`Dialogue: ${patch.dialogue}`);
    if (block.length > 1) {
      const prefix = raw.trimEnd();
      return prefix.length > 0
        ? `${prefix}\n\n${block.join('\n')}`
        : block.join('\n');
    }
  }

  return out.join('\n');
}
