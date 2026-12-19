const supportedProductHosts = {
  'shopee.co.th',
  'www.shopee.co.th',
  's.shopee.co.th',
};

/// Returns null when valid, otherwise a Thai error message.
String? validateProductUrl(String? raw) {
  final value = (raw ?? '').trim();
  if (value.isEmpty) return 'กรุณาวางลิงก์สินค้า';
  final uri = Uri.tryParse(value);
  if (uri == null || uri.scheme != 'https' || uri.host.isEmpty) {
    return 'ลิงก์ต้องขึ้นต้นด้วย https://';
  }
  if (!supportedProductHosts.contains(uri.host.toLowerCase())) {
    return 'รองรับเฉพาะลิงก์จาก shopee.co.th (รวม s.shopee.co.th)';
  }
  return null;
}
