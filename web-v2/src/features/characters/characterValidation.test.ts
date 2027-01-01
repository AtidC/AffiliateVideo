import { describe, expect, it } from 'vitest';
import {
  CHARACTER_CONSENT_VERSION,
  validateCharacterCreate,
} from './characterValidation';

describe('CHARACTER_CONSENT_VERSION', () => {
  it('is v1', () => {
    expect(CHARACTER_CONSENT_VERSION).toBe('v1');
  });
});

describe('validateCharacterCreate', () => {
  const valid = {
    name: 'ตัวละครของฉัน',
    sourceUri: 'https://img/face.jpg',
    consentAccepted: true,
  };

  it('accepts a complete submission', () => {
    expect(validateCharacterCreate(valid)).toBeNull();
  });

  it('rejects an empty name', () => {
    const message = validateCharacterCreate({ ...valid, name: '   ' });
    expect(message).toContain('ตั้งชื่อตัวละคร');
  });

  it('rejects a missing source image', () => {
    const message = validateCharacterCreate({ ...valid, sourceUri: '' });
    expect(message).toContain('เลือกรูปใบหน้า');
  });

  it('rejects missing face consent', () => {
    const message = validateCharacterCreate({ ...valid, consentAccepted: false });
    expect(message).toContain('ยืนยันสิทธิ์');
  });
});
