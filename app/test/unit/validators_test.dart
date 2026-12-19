import 'package:affiliate_video/core/utils/money_formatter.dart';
import 'package:affiliate_video/core/utils/validators.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('validateProductUrl', () {
    test('accepts supported domains', () {
      expect(validateProductUrl('https://shopee.co.th/product/1'), isNull);
      expect(validateProductUrl('https://www.shopee.co.th/product/1'), isNull);
      expect(validateProductUrl('https://s.shopee.co.th/LpdK5fTW7'), isNull);
    });

    test('rejects unsupported or insecure URLs', () {
      expect(validateProductUrl(''), isNotNull);
      expect(validateProductUrl('http://shopee.co.th/product/1'), isNotNull);
      expect(validateProductUrl('https://lazada.co.th/item'), isNotNull);
      expect(validateProductUrl('https://evil.com/shopee.co.th'), isNotNull);
      expect(validateProductUrl('https://thaimart.com/item/1'), isNotNull);
      expect(validateProductUrl('https://www.thaimart.com/item/1'), isNotNull);
      expect(validateProductUrl('https://app.thaimart.com/p/JjnMAXkf'), isNotNull);
    });
  });

  test('formatSatang formats THB', () {
    expect(formatSatang(25000), '฿250.00');
    expect(formatSatang(10400), '฿104.00');
    expect(formatSatang(6), '฿0.06');
    expect(formatSatang(-600), '-฿6.00');
  });
}
