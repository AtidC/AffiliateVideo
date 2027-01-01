import { describe, expect, it } from 'vitest';
import { expandBeatsForEditor, formatLineEventParts, isStandaloneSfx } from './ShotTimeline';

describe('formatLineEventParts', () => {
  it('formats synced dialogue as a natural Thai sentence', () => {
    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'สาวอวบ',
        mode: 'synced',
        delivery: 'เป็นกันเอง',
        text: 'หวานแบบฝรั่งเศสเลยเนอะ',
      }),
    ).toEqual({
      kind: 'synced',
      prefix: 'สาวอวบ พูดด้วยน้ำเสียง เป็นกันเอง',
      quote: '"หวานแบบฝรั่งเศสเลยเนอะ"',
    });

    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'น้องเมย์',
        mode: 'synced',
        text: 'ใส่สบายมาก',
      }),
    ).toEqual({
      kind: 'synced',
      prefix: 'น้องเมย์ พูด',
      quote: '"ใส่สบายมาก"',
    });
  });

  it('formats offscreen, vo, and inner_monologue modes clearly', () => {
    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'เพื่อน',
        mode: 'offscreen',
        delivery: 'ขำเบา ๆ',
        text: 'ขอพิกัดด่วน',
      }),
    ).toEqual({
      kind: 'offscreen',
      prefix: 'เพื่อน (พูดนอกเฟรม) น้ำเสียง ขำเบา ๆ',
      quote: '"ขอพิกัดด่วน"',
    });

    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'ผู้บรรยาย',
        mode: 'vo',
        delivery: 'อบอุ่น',
        text: 'เช้าไหนรีบ ๆ แค่หยิบตัวนี้',
      }),
    ).toEqual({
      kind: 'vo',
      prefix: 'ผู้บรรยาย (เสียงบรรยายคลอภาพ) น้ำเสียง อบอุ่น',
      quote: '"เช้าไหนรีบ ๆ แค่หยิบตัวนี้"',
    });

    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'น้องเมย์',
        mode: 'inner_monologue',
        text: 'ชุดนี้ทรงสวยกว่าที่คิด',
      }),
    ).toEqual({
      kind: 'inner_monologue',
      prefix: 'น้องเมย์ (คิดในใจ)',
      quote: '"ชุดนี้ทรงสวยกว่าที่คิด"',
    });

    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'สาวอวบ',
        mode: 'synced',
        delivery: 'ยิ้มกว้างขึ้นเล็กน้อย น้ำเสียงประหลาดใจในทางที่ดี',
        text: 'เอ๊ะ ทรงสวยกว่าที่คิดนะ',
      }),
    ).toEqual({
      kind: 'synced',
      prefix: 'สาวอวบ ยิ้มกว้างขึ้นเล็กน้อย พูดด้วยน้ำเสียง ประหลาดใจในทางที่ดี',
      quote: '"เอ๊ะ ทรงสวยกว่าที่คิดนะ"',
    });

    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'สาวอวบ',
        mode: 'synced',
        delivery: 'น้ำเสียงประหลาดใจในทางที่ดี',
        text: 'ดีเกินคาดเลย',
      }),
    ).toEqual({
      kind: 'synced',
      prefix: 'สาวอวบ พูดด้วยน้ำเสียง ประหลาดใจในทางที่ดี',
      quote: '"ดีเกินคาดเลย"',
    });

    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'สาวอวบ',
        mode: 'synced',
        delivery: 'พูดอย่างตื่นเต้น',
        text: 'ต้องรีบเก็บแล้ว',
      }),
    ).toEqual({
      kind: 'synced',
      prefix: 'สาวอวบ พูดอย่างตื่นเต้น',
      quote: '"ต้องรีบเก็บแล้ว"',
    });

    expect(
      formatLineEventParts({
        type: 'line',
        speaker: 'เพื่อน',
        mode: 'offscreen',
        delivery: 'น้ำเสียงขำเบา ๆ',
        text: 'เดี๋ยวก่อนนะ',
      }),
    ).toEqual({
      kind: 'offscreen',
      prefix: 'เพื่อน (พูดนอกเฟรม) น้ำเสียง ขำเบา ๆ',
      quote: '"เดี๋ยวก่อนนะ"',
    });
  });
});

describe('expandBeatsForEditor', () => {
  it('splits multi-line direction beats into 1-line-per-event rows while preserving line beats', () => {
    expect(
      expandBeatsForEditor({
        beats: [
          {
            type: 'direction',
            text: 'Medium full shot เพลงจังหวะสดใสกำลังเล่นอยู่\nสาวอวบหมุนตัวช้า ๆ\n\nเพลงหยุดกะทันหัน',
          },
          {
            type: 'line',
            speaker: 'สาวอวบ',
            mode: 'synced',
            delivery: 'เป็นกันเอง',
            text: 'หวานแบบฝรั่งเศสเลยเนอะ',
          },
          {
            type: 'direction',
            text: 'ค้างท่านิ่งยิ้มให้กล้อง',
          },
        ],
      }),
    ).toEqual([
      { type: 'direction', text: 'Medium full shot เพลงจังหวะสดใสกำลังเล่นอยู่' },
      { type: 'direction', text: 'สาวอวบหมุนตัวช้า ๆ' },
      { type: 'direction', text: 'เพลงหยุดกะทันหัน' },
      {
        type: 'line',
        speaker: 'สาวอวบ',
        mode: 'synced',
        delivery: 'เป็นกันเอง',
        text: 'หวานแบบฝรั่งเศสเลยเนอะ',
      },
      { type: 'direction', text: 'ค้างท่านิ่งยิ้มให้กล้อง' },
    ]);
  });

  it('expands legacy flat shots and empty shots safely', () => {
    expect(
      expandBeatsForEditor({
        camera: 'Medium shot',
        action: 'Hold product',
        dialogue: 'ลองดูตัวนี้เลย',
      }),
    ).toEqual([
      { type: 'direction', text: 'Medium shot · Hold product' },
      { type: 'line', mode: 'synced', text: 'ลองดูตัวนี้เลย' },
    ]);

    expect(expandBeatsForEditor({ beats: [] })).toEqual([
      { type: 'direction', text: '' },
    ]);
  });
});

describe('isStandaloneSfx', () => {
  it('detects natural Thai SFX without braces and legacy braced SFX', () => {
    expect(isStandaloneSfx('เสียงผ้าเสียดสีเบา ๆ ตอนชายกระโปรงขยับ')).toBe(true);
    expect(isStandaloneSfx('เสียงปิ๊งใส ๆ ดังขึ้นสั้น ๆ')).toBe(true);
    expect(isStandaloneSfx('{soft fabric rustle}')).toBe(true);
  });

  it('does not misclassify speech cues or regular direction lines', () => {
    expect(isStandaloneSfx('เสียงพูดชัดเจนอยู่หน้าเพลง')).toBe(false);
    expect(isStandaloneSfx('เสียงบรรยายคลอเบา ๆ')).toBe(false);
    expect(isStandaloneSfx('เสียงคนพูดแทรก')).toBe(false);
    expect(isStandaloneSfx('สาวอวบหมุนตัวช้า ๆ')).toBe(false);
    expect(isStandaloneSfx('')).toBe(false);
  });
});
