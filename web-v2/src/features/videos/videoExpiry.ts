export interface VideoExpiryInfo {
  expired: boolean;
  urgent: boolean;
  label: string;
}

function formatThaiShortDate(date: Date): string {
  return date.toLocaleDateString('th-TH', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  });
}

/** Formats the 7-day retention expiry date and remaining time in Thai. */
export function formatVideoExpiry(
  expiresAtIso?: string,
  nowMs: number = Date.now(),
): VideoExpiryInfo | null {
  if (!expiresAtIso) return null;
  const targetMs = Date.parse(expiresAtIso);
  if (!Number.isFinite(targetMs)) return null;

  const dateText = formatThaiShortDate(new Date(targetMs));
  const diffMs = targetMs - nowMs;
  if (diffMs <= 0) {
    return {
      expired: true,
      urgent: true,
      label: `หมดอายุแล้ว (${dateText})`,
    };
  }

  const hoursLeft = Math.ceil(diffMs / (60 * 60 * 1000));
  if (hoursLeft < 24) {
    return {
      expired: false,
      urgent: true,
      label: `หมดอายุ ${dateText} (เหลือ ${hoursLeft} ชม.)`,
    };
  }

  const daysLeft = Math.ceil(diffMs / (24 * 60 * 60 * 1000));
  return {
    expired: false,
    urgent: daysLeft <= 2,
    label: `หมดอายุ ${dateText} (เหลือ ${daysLeft} วัน)`,
  };
}
