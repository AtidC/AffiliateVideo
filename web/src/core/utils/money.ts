/// Formats integer satang as THB, e.g. 12345 -> "฿123.45".
export function formatSatang(satang: number): string {
  const negative = satang < 0;
  const abs = Math.abs(satang);
  const whole = Math.floor(abs / 100);
  const frac = String(abs % 100).padStart(2, '0');
  return `${negative ? '-' : ''}฿${whole}.${frac}`;
}
