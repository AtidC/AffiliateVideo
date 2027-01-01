import { describe, expect, it } from 'vitest';
import { formatVideoExpiry } from './videoExpiry';

describe('formatVideoExpiry', () => {
  const now = Date.parse('2026-12-28T10:00:00Z');

  it('returns null for missing or invalid dates', () => {
    expect(formatVideoExpiry(undefined, now)).toBeNull();
    expect(formatVideoExpiry('not-a-date', now)).toBeNull();
  });

  it('formats normal expiry (>= 3 days left) as non-urgent', () => {
    const info = formatVideoExpiry('2027-01-04T10:00:00Z', now);
    expect(info?.expired).toBe(false);
    expect(info?.urgent).toBe(false);
    expect(info?.label).toContain('เหลือ 7 วัน');
  });

  it('flags expiry <= 2 days left as urgent', () => {
    const info = formatVideoExpiry('2026-12-30T09:00:00Z', now);
    expect(info?.expired).toBe(false);
    expect(info?.urgent).toBe(true);
    expect(info?.label).toContain('เหลือ 2 วัน');
  });

  it('shows remaining hours when under 24 hours', () => {
    const info = formatVideoExpiry('2026-12-28T15:30:00Z', now);
    expect(info?.expired).toBe(false);
    expect(info?.urgent).toBe(true);
    expect(info?.label).toContain('เหลือ 6 ชม.');
  });

  it('marks past timestamps as expired', () => {
    const info = formatVideoExpiry('2026-12-27T10:00:00Z', now);
    expect(info?.expired).toBe(true);
    expect(info?.urgent).toBe(true);
    expect(info?.label).toContain('หมดอายุแล้ว');
  });
});
