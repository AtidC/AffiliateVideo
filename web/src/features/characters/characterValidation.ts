export const CHARACTER_CONSENT_VERSION = 'v1';

export interface CharacterCreateValidation {
  name: string;
  sourceUri: string;
  consentAccepted: boolean;
}

/** Returns a Thai error message, or null when the input is valid. */
export function validateCharacterCreate(
  input: CharacterCreateValidation,
): string | null {
  if (input.name.trim().length === 0) {
    return 'กรุณาตั้งชื่อตัวละคร';
  }
  if (input.sourceUri.trim().length === 0) {
    return 'กรุณาเลือกรูปใบหน้าก่อนบันทึก';
  }
  if (!input.consentAccepted) {
    return 'กรุณายืนยันสิทธิ์การใช้รูปภาพใบหน้าก่อนบันทึก';
  }
  return null;
}
