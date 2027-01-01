export type VideoArchetype =
  | 'presenter'
  | 'visual_proof'
  | 'visual_asmr'
  | 'visual_rhythm'
  | 'dialogue_skit'
  | 'narrated_story';

export type VoiceMode =
  | 'character'
  | 'narrator'
  | 'offscreen_person'
  | 'none';

export type BriefVisualKey =
  | 'product_demo'
  | 'before_after'
  | 'pov_review'
  | 'tryon_fit'
  | 'problem_compare'
  | 'unboxing_asmr'
  | 'allure_dance';

export interface BriefPreset {
  id: string;
  archetype: VideoArchetype;
  defaultVoiceMode: VoiceMode;
  tier: 1 | 2 | 3;
  title: string;
  shortLabel: string;
  visualKey: BriefVisualKey;
  effectBadge: string;
  flowSteps: [string, string, string];
  viewerImpact: string;
  recommendedSeconds: number;
}

export const VOICE_MODE_OPTIONS: Array<{
  id: VoiceMode;
  label: string;
  shortLabel: string;
  desc: string;
}> = [
  {
    id: 'character',
    label: 'ตัวละครพูดเอง',
    shortLabel: 'ตัวละครพูด',
    desc: 'ตัวละครในจอพูดภาษาไทย ขยับปากตรงเสียง',
  },
  {
    id: 'narrator',
    label: 'เสียงพากย์ (Narrator)',
    shortLabel: 'Narrator',
    desc: 'เสียงผู้บรรยายชัดแบบ studio พากย์ทับภาพ (คนในจอไม่ขยับปาก)',
  },
  {
    id: 'offscreen_person',
    label: 'คนหลังกล้อง',
    shortLabel: 'คนหลังกล้อง',
    desc: 'เสียงคนจริงหลังกล้องคุยโต้ตอบหรือถ่ายเองพูดเอง (ไม่เห็นหน้าคนหลังกล้อง)',
  },
  {
    id: 'none',
    label: 'ไม่มีเสียงคนพูด',
    shortLabel: 'ไม่พูด (SFX)',
    desc: 'เน้นเสียงประกอบจริง {SFX} / ASMR / BGM (ไปพากย์เองใน Editor ได้)',
  },
];

// ── 7 Flat High-Converting Affiliate Presets (2-Second Rule + Raw Smartphone Realism + Kinetic Camera) ──
export const BRIEF_PRESETS: BriefPreset[] = [
  {
    id: 'product-demo',
    archetype: 'visual_proof',
    defaultVoiceMode: 'character',
    tier: 1,
    title: 'โชว์ใช้งานจริง / Demo & Swatch',
    shortLabel: 'โชว์ใช้งานจริง',
    visualKey: 'product_demo',
    effectBadge: 'เห็นของจริงไว',
    flowSteps: ['ลงมือใช้ทันที 2 วิแรก', 'Macro เนื้อ/กลไกชัด ๆ', 'รีแอ็กชันชวนกดดู'],
    viewerImpact: 'ใช้ได้ทุกหมวดสินค้า (ลิป เซรั่ม Gadget อาหาร) ให้ภาพการลองใช้จริงปิดความลังเลไว',
    recommendedSeconds: 15,
  },
  {
    id: 'before-after',
    archetype: 'visual_proof',
    defaultVoiceMode: 'character',
    tier: 1,
    title: 'Before–After / พิสูจน์ผลลัพธ์',
    shortLabel: 'Before–After',
    visualKey: 'before_after',
    effectBadge: 'เห็นผลต่างไว',
    flowSteps: ['Before ชัด 2 วิแรก', 'เปลี่ยนฉากแบบ whip-pan/wipe', 'After คาตาแสงเดิม'],
    viewerImpact: 'เห็นความเปลี่ยนแปลงจริงในแสงธรรมชาติ ช่วยหยุดนิ้วและตัดสินใจกดตะกร้าไวขึ้น',
    recommendedSeconds: 15,
  },
  {
    id: 'pov-review',
    archetype: 'presenter',
    defaultVoiceMode: 'offscreen_person',
    tier: 2,
    title: 'POV เพื่อนป้ายยา (เสียงหลังกล้อง)',
    shortLabel: 'POV ป้ายยา',
    visualKey: 'pov_review',
    effectBadge: 'น่าเชื่อถือ + กดดูไว',
    flowSteps: ['มือจับลองใช้มุม POV', 'พลิกรับแสงโชว์จุดว้าว', 'พูดสั้นเหมือนเพื่อนบอก'],
    viewerImpact: 'ลดความรู้สึกโฆษณาและเลี่ยงปัญหา lip-sync แข็ง คนดูเชื่อและอยากกดเช็กลิงก์',
    recommendedSeconds: 15,
  },
  {
    id: 'tryon-fit',
    archetype: 'visual_proof',
    defaultVoiceMode: 'character',
    tier: 1,
    title: 'ลองใส่ / โชว์ทรง',
    shortLabel: 'ลองใส่ / โชว์ทรง',
    visualKey: 'tryon_fit',
    effectBadge: 'ลดลังเลเรื่องทรง',
    flowSteps: ['ใส่จริง 2 วิแรก', 'เดิน/หมุน/cut ดีเทล', 'สรุปฟีลการสวมใส่'],
    viewerImpact: 'เห็นทรงจริงและการทิ้งตัวตอนเคลื่อนไหวในแสงจริง ลดความกลัวซื้อแล้วไม่ตรงปก',
    recommendedSeconds: 15,
  },
  {
    id: 'problem-compare',
    archetype: 'presenter',
    defaultVoiceMode: 'character',
    tier: 2,
    title: 'เทียบเก่า–ใหม่ / แก้ปัญหา',
    shortLabel: 'เทียบเก่า–ใหม่',
    visualKey: 'problem_compare',
    effectBadge: 'เทียบชัดตัดสินใจง่าย',
    flowSteps: ['วิธีเดิมยุ่งยาก', 'ตัดเทียบของใหม่ 1 คลิก', 'รีแอ็กชัน + กดตะกร้า'],
    viewerImpact: 'เห็นความต่างด้วยตาและเสียง {SFX} ทันทีว่าทำไมควรเปลี่ยนมาใช้ตัวนี้',
    recommendedSeconds: 15,
  },
  {
    id: 'unboxing-asmr',
    archetype: 'visual_asmr',
    defaultVoiceMode: 'none',
    tier: 1,
    title: 'แกะกล่อง / Texture & ASMR',
    shortLabel: 'แกะกล่อง / Texture',
    visualKey: 'unboxing_asmr',
    effectBadge: 'เสียงจริง + น่าลอง',
    flowSteps: ['สัมผัส/เสียงแกะ 2 วิแรก', 'Macro สลับมุมไว ๆ', 'Hero texture shot'],
    viewerImpact: 'กระตุ้นความอยากลองด้วยภาพเนื้อสัมผัสใกล้ ๆ และเสียง {SFX} คมกริบแบบไม่ต้องพูดเยอะ',
    recommendedSeconds: 15,
  },
  {
    id: 'allure-dance',
    archetype: 'visual_rhythm',
    defaultVoiceMode: 'none',
    tier: 1,
    title: 'โชว์ลุค / ตามบีต',
    shortLabel: 'โชว์ลุค / ตามบีต',
    visualKey: 'allure_dance',
    effectBadge: 'ดึงสายตา + ดูซ้ำ',
    flowSteps: ['โพสเปิดตรงบีต', 'กล้อง push/pull ตามจังหวะ', 'จบค้างลุคมั่นใจ'],
    viewerImpact: 'ดึงคนหยุดไถและดูซ้ำด้วยจังหวะเพลงกับลุคที่มั่นใจ (เหมาะกับ Motion Ref @Video1)',
    recommendedSeconds: 15,
  },
];

export interface PresetCastDefaultSpec {
  cast: Array<{ name: string; visualSource: 'ai' | 'offscreen' }>;
  noSpeech: boolean;
  narratorEnabled: boolean;
  bgmMode: 'ai' | 'none';
}

/**
 * Returns sensible v2.4 cast[] + clipAudio defaults for a given preset ID
 * without touching or prefilling briefText.
 */
export function getPresetCastDefaults(presetId: string): PresetCastDefaultSpec {
  switch (presetId) {
    case 'pov-review':
      return {
        cast: [{ name: 'คนหลังกล้อง', visualSource: 'offscreen' }],
        noSpeech: false,
        narratorEnabled: false,
        bgmMode: 'none',
      };
    case 'unboxing-asmr':
      return { cast: [], noSpeech: true, narratorEnabled: false, bgmMode: 'none' };
    case 'allure-dance':
      return {
        cast: [{ name: 'ตัวละครหลัก', visualSource: 'ai' }],
        noSpeech: true,
        narratorEnabled: false,
        bgmMode: 'ai',
      };
    default:
      return {
        cast: [{ name: 'ตัวละครหลัก', visualSource: 'ai' }],
        noSpeech: false,
        narratorEnabled: false,
        bgmMode: 'ai',
      };
  }
}
