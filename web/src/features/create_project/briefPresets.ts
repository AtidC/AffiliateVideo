export type BriefGoal = 'convert' | 'follow';

export interface BriefGoalMeta {
  id: BriefGoal;
  label: string;
}

export interface BriefPreset {
  id: string;
  goal: BriefGoal;
  title: string;
  effectBadge: string;
  flowSteps: [string, string, string];
  viewerImpact: string;
  recommendedSeconds: number;
  briefText: string;
}

export const BRIEF_GOALS: BriefGoalMeta[] = [
  {
    id: 'convert',
    label: 'เน้นคนกดตะกร้า',
  },
  {
    id: 'follow',
    label: 'เน้นคนกดติดตาม',
  },
];

export const BRIEF_PRESETS: BriefPreset[] = [
  {
    id: 'solve-in-3s',
    goal: 'convert',
    title: 'แก้ปัญหาให้จบใน 3 วิ',
    effectBadge: 'กดตะกร้าไว',
    flowSteps: ['เปิดด้วยปัญหา', 'โชว์แก้ด้วยภาพจริง', 'CTA ชัด'],
    viewerImpact: 'คนที่มีปัญหานี้จะหยุดดูทันทีและเห็นประโยชน์โดยไม่ต้องเดา',
    recommendedSeconds: 15,
    briefText:
      'เปิดด้วย pain point ที่คนเจอทุกวัน แล้วโชว์สินค้าช่วยแก้ปัญหาให้เห็นชัดด้วยภาพจริงภายใน 3 วินาทีแรก ปิดด้วย CTA ชวนกดตะกร้าแบบกระชับ',
  },
  {
    id: 'hands-on-proof',
    goal: 'convert',
    title: 'ทดสอบใช้งานจริงแบบไม่กั๊ก',
    effectBadge: 'ลดความลังเล',
    flowSteps: ['จับ/แกะของจริง', 'close-up วัสดุและกลไก', 'สรุปจุดคุ้มค่า'],
    viewerImpact: 'ลดความกลัว “ไม่ตรงปก” ทำให้คนที่สนใจอยู่แล้วกล้ากดซื้อมากขึ้น',
    recommendedSeconds: 15,
    briefText:
      'เน้น hands-on demo ถ่าย close-up มือจับ วัสดุ กลไก และความแข็งแรงตอนใช้งานจริง ไม่เน้นพูดอวยแต่ให้ภาพพิสูจน์เอง',
  },
  {
    id: 'before-after',
    goal: 'convert',
    title: 'เทียบก่อน–หลังให้เห็นชัด',
    effectBadge: 'CTR ตะกร้าสูง',
    flowSteps: ['สภาพก่อนใช้', 'ใช้งานต่อเนื่อง', 'ผลลัพธ์ + ชวนกดดู'],
    viewerImpact: 'เห็นความต่างด้วยตาเปล่าในคลิปเดียว จึงกระตุ้นยอดกดดูสินค้าได้ดีมาก',
    recommendedSeconds: 20,
    briefText:
      'โชว์สภาพก่อนใช้เทียบกับหลังใช้จริงแบบเห็นความต่างชัดเจนด้วยตาเปล่า แล้วสรุปความคุ้มค่าพร้อมชวนกดดูรายละเอียดสินค้าตอนท้าย',
  },
  {
    id: 'food-craving-taste',
    goal: 'convert',
    title: 'ชวนหิว + ชิมจริง',
    effectBadge: 'ชวนหิว + กดซื้อ',
    flowSteps: ['Close-up แกะ/ชง/เท', 'ชิมคำแรก', 'บอกรสชาติ + กดตะกร้า'],
    viewerImpact: 'กระตุ้นความอยากกินใน 3 วิแรก และช่วยคนดูนึกภาพรสชาติได้จริง',
    recommendedSeconds: 15,
    briefText:
      'เปิดด้วยภาพ close-up ตอนแกะ ชง เท หรือตักให้เห็นเนื้อสัมผัสและสีสันน่ากินใน 3 วินาทีแรก จากนั้นชิมหรือจิบคำแรกให้เรียบร้อยก่อนแล้วค่อยพูดรีแอ็กชันบอกรสชาติแบบจริงใจ ปิดด้วย CTA ชวนกดตะกร้า',
  },
  {
    id: 'daily-pov',
    goal: 'follow',
    title: 'POV ชีวิตประจำวัน (ไม่ขายตรง)',
    effectBadge: 'คนอิน + กดติดตาม',
    flowSteps: ['โมเมนต์ที่คนอิน', 'สินค้าเป็นตัวช่วยเนียน ๆ', 'จบฟีลเพื่อนเล่า'],
    viewerImpact: 'ดูไม่เหมือนโฆษณา คนรู้สึก “นี่มันชีวิตเราเลย” แล้วกด follow ดูตอนต่อไป',
    recommendedSeconds: 15,
    briefText:
      'เล่าเป็นมุมมอง POV ชีวิตจริงที่คนดูอินตามได้ง่าย ให้สินค้าโผล่มาเป็นตัวช่วยแบบเนียน ๆ ภาษาพูดเป็นกันเองเหมือนเพื่อนเล่าเรื่อง',
  },
  {
    id: 'asmr-aesthetic',
    goal: 'follow',
    title: 'ASMR ใช้งานจริง ภาพสวย เสียงชัด',
    effectBadge: 'ดูเพลิน + ดูซ้ำสูง',
    flowSteps: ['แสงสวยสบายตา', 'ชูเสียงเท/ชง/กรอบ/คลิกจริง', 'พูดสั้นนุ่มกระชับ'],
    viewerImpact: 'เพิ่ม watch time และอัตราดูซ้ำ ทำให้อัลกอริทึมดันคลิปไปหาคนใหม่',
    recommendedSeconds: 15,
    briefText:
      'เน้นแสงธรรมชาติอุ่น ๆ จังหวะช้าสบายตา ชูเสียงฟิสิกส์จริง (เสียงเท ชง กรอบ คลิก หรือแกะจริง) บทพูดสั้นนุ่มหรือไม่พูดเยอะ',
  },
  {
    id: 'life-hack-value',
    goal: 'follow',
    title: 'ทริกชีวิตดีขึ้น + แทรกสินค้า',
    effectBadge: 'ยอด Save + Follow',
    flowSteps: ['เปิดด้วยทริกแก้ปัญหา', 'สาธิตวิธีทำตามง่าย', 'แทรกสินค้าปิดท้าย'],
    viewerImpact: 'คนได้ประโยชน์ทันทีแม้ยังไม่ซื้อ ทำให้กด Save และติดตามช่องไว้ดูทริกใหม่',
    recommendedSeconds: 20,
    briefText:
      'เปิดด้วยไอเดียหรือทริกแก้ปัญหาชีวิตประจำวัน (ให้ value ก่อน) แล้วค่อยโชว์ว่าสินค้านี้ช่วยให้ทำตามได้ง่ายขึ้น',
  },
];
