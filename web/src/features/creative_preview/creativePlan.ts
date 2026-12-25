export interface StoryboardScene {
  id: string;
  purpose: string;
  durationSeconds: number;
  visualAction: string;
  camera: string;
  voiceover: string;
  onScreenText: string;
  r2vPrompt: string;
}

export interface CreativePlan {
  projectId: string;
  revision: number;
  status: string;
  productTitle: string;
  concept: string;
  audience: string;
  character: string;
  visualDirection: string;
  hook: string;
  script: string;
  audio: string;
  cta: string;
  rationale: string;
  videoPrompt: string;
  scenes: StoryboardScene[];
  estimatedCostSatang: number;
  facts: string[];
  unknowns: string[];
}

export function totalSeconds(plan: CreativePlan): number {
  return plan.scenes.reduce((sum, s) => sum + s.durationSeconds, 0);
}

export function creativePlanFromJson(
  json: Record<string, unknown>,
  estimatedCostSatang = 0,
): CreativePlan {
  const product = (json.product as Record<string, unknown> | undefined) ?? {};
  const scenes = ((json.scenes as unknown[] | undefined) ?? [])
    .filter((s): s is Record<string, unknown> => typeof s === 'object' && s !== null)
    .map((s) => ({
      id: String(s.sceneId ?? ''),
      purpose: String(s.purpose ?? ''),
      durationSeconds: Number(s.durationSeconds ?? 0),
      visualAction: String(s.visualAction ?? ''),
      camera: String(s.camera ?? ''),
      voiceover: String(s.voiceover ?? ''),
      onScreenText: String(s.onScreenText ?? ''),
      r2vPrompt: String(s.r2vPrompt ?? ''),
    }));
  return {
    projectId: String(json.projectId ?? ''),
    revision: Number(json.revision ?? 1),
    status: String(json.status ?? 'draft'),
    productTitle: String(json.productTitle ?? ''),
    concept: String(json.concept ?? ''),
    audience: String(json.audience ?? ''),
    character: String(json.character ?? ''),
    visualDirection: String(json.visualDirection ?? ''),
    hook: String(json.hook ?? ''),
    script: String(json.script ?? ''),
    audio: String(json.audio ?? ''),
    cta: String(json.cta ?? ''),
    rationale: String(json.rationale ?? ''),
    videoPrompt:
      String(json.videoPrompt ?? '') ||
      scenes.map((scene) => scene.r2vPrompt).filter(Boolean).join('\n\n'),
    scenes,
    estimatedCostSatang,
    facts: ((product.facts as unknown[] | undefined) ?? []).filter(
      (f): f is string => typeof f === 'string',
    ),
    unknowns: ((product.unknowns as unknown[] | undefined) ?? []).filter(
      (u): u is string => typeof u === 'string',
    ),
  };
}

/// Mock plan used until the backend creative-preview endpoint is wired.
export const mockCreativePlan: CreativePlan = {
  projectId: '',
  revision: 1,
  status: 'draft',
  productTitle: 'เซรั่ม Vitamin C — Morning Routine',
  concept:
    '“เช้าที่อยากดูแลตัวเองให้ดีขึ้น” เล่าเป็น Morning Routine แบบเป็นธรรมชาติ ให้สินค้าเป็นส่วนหนึ่งของกิจวัตร ไม่เปิดคลิปด้วยการขายตรง',
  audience:
    'วัยทำงานอายุ 22–35 ปี สนใจดูแลผิวและชอบคอนเทนต์ไลฟ์สไตล์ที่ดูจริงใจ',
  character: 'หญิงวัยทำงาน ลุคธรรมชาติ เป็นกันเอง เสื้อผ้าโทนครีม',
  visualDirection:
    'ห้องนอนแสงเช้า โทนอุ่นครีม-เขียว กล้อง handheld เบา ๆ ภาพ lifestyle กึ่ง cinematic',
  hook: '“ช่วงนี้เราเริ่มกลับมาใส่ใจตัวเองตั้งแต่ตอนเช้า...”',
  script: 'ช่วงนี้เราเริ่มกลับมาใส่ใจตัวเองตั้งแต่ตอนเช้า...',
  audio:
    'เสียงบรรยากาศยามเช้า ดนตรี acoustic เบา ๆ และเสียงเปิดฝาขวด / วางผลิตภัณฑ์',
  cta: 'ลองดูรายละเอียดเพิ่มเติมได้เลย',
  rationale:
    'รูปแบบ Routine ทำให้ผู้ชมเข้าใจบริบทการใช้สินค้าได้เร็ว และเปิดพื้นที่ให้เล่าเรื่องอย่างเป็นธรรมชาติ โดยไม่ต้องพึ่งคำกล่าวอ้างที่ยังไม่ยืนยัน',
  videoPrompt:
    'Create a 9:16 vertical affiliate Reel. Keep the product and character visually consistent across all shots. Use physically plausible actions, no duplicate or spawned objects, and maintain character wardrobe and identity.',
  scenes: [
    {
      id: 'scene-01',
      purpose: 'HOOK',
      durationSeconds: 5,
      visualAction: 'ตัวละครเปิดม่าน แสงเช้าส่องเข้ามา ก่อนหยิบผลิตภัณฑ์ขึ้นมาดู',
      camera: 'Medium close-up, slow push-in',
      voiceover: 'เช้าที่ดี เริ่มจากการดูแลตัวเอง',
      onScreenText: 'ปัญหาที่เจอทุกวัน',
      r2vPrompt: '',
    },
    {
      id: 'scene-02',
      purpose: 'PRODUCT',
      durationSeconds: 5,
      visualAction:
        'Close-up ผลิตภัณฑ์บนโต๊ะ ตัวละครหยดเซรั่มลงบนปลายนิ้ว (อ้างอิงภาพสินค้า)',
      camera: 'Product close-up, gentle pan',
      voiceover: 'เพิ่มช่วงเวลาดี ๆ ให้กับ Routine ของเรา',
      onScreenText: 'ช่วงเวลาที่ดูแลตัวเอง',
      r2vPrompt: '',
    },
    {
      id: 'scene-03',
      purpose: 'CTA',
      durationSeconds: 5,
      visualAction:
        'ตัวละครยิ้มให้กล้อง วางผลิตภัณฑ์ในเฟรม พร้อมข้อความชวนดูรายละเอียด',
      camera: 'Medium shot, static',
      voiceover: 'ลองดูรายละเอียดเพิ่มเติมได้เลย',
      onScreenText: 'ชวนเริ่ม Routine ของตัวเอง',
      r2vPrompt: '',
    },
  ],
  estimatedCostSatang: 11000,
  facts: [],
  unknowns: [],
};
