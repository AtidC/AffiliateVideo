const supportedProductHosts = new Set([
  'shopee.co.th',
  'www.shopee.co.th',
  's.shopee.co.th',
]);

/// Returns null when valid, otherwise a Thai error message.
export function validateProductUrl(raw: string | null | undefined): string | null {
  const value = (raw ?? '').trim();
  if (value.length === 0) return 'กรุณาวางลิงก์สินค้า';
  let uri: URL;
  try {
    uri = new URL(value);
  } catch {
    return 'ลิงก์ต้องขึ้นต้นด้วย https://';
  }
  if (uri.protocol !== 'https:' || uri.hostname.length === 0) {
    return 'ลิงก์ต้องขึ้นต้นด้วย https://';
  }
  if (!supportedProductHosts.has(uri.hostname.toLowerCase())) {
    return 'รองรับเฉพาะลิงก์จาก shopee.co.th (รวม s.shopee.co.th)';
  }
  return null;
}
