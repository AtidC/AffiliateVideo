/// Formats integer satang as THB, e.g. 12345 -> "฿123.45".
String formatSatang(int satang) {
  final negative = satang < 0;
  final abs = satang.abs();
  final whole = abs ~/ 100;
  final frac = (abs % 100).toString().padLeft(2, '0');
  return '${negative ? '-' : ''}฿$whole.$frac';
}
