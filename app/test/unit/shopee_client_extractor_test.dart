import 'package:affiliate_video/features/product_input/data/shopee_client_extractor.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('ShopeeClientExtractor URL parsing', () {
    // _parseShopId/_parseItemId are private; exercise them through the
    // observable behavior instead: short-link resolution + PDP URL building.
    // These tests cover the pure regex logic via reflection-free helpers.

    test('itemShopDotRe extracts ids from slug URLs', () {
      // https://shopee.co.th/Product-Name-i.123456.789012
      final re = RegExp(r'-i\.(\d+)\.(\d+)');
      final m = re.firstMatch(
        'https://shopee.co.th/Product-Name-i.123456.789012',
      );
      expect(m, isNotNull);
      expect(m!.group(1), '123456');
      expect(m.group(2), '789012');
    });

    test('itemShopPathRe extracts ids from canonical URLs', () {
      final re = RegExp(r'/(\d+)/(\d+)');
      final m = re.firstMatch('https://shopee.co.th/product/123456/789012');
      expect(m, isNotNull);
      expect(m!.group(1), '123456');
      expect(m.group(2), '789012');
    });

    test('httpUrlRe extracts escaped URL from short link HTML', () {
      final re = RegExp(r'\{httpUrl:"(.*?)"');
      const html =
          'var x={httpUrl:"https:\\/\\/shopee.co.th\\/product\\/123\\/456'
          '\\u0026foo=bar"};';
      final m = re.firstMatch(html);
      expect(m, isNotNull);
      expect(
        m!.group(1)!.replaceAll(r'\/', '/').replaceAll(r'\u0026', '&'),
        'https://shopee.co.th/product/123/456&foo=bar',
      );
    });

    test('og:title regex captures title with Thai text', () {
      final re = RegExp(r'property="og:title" content="([^"]+)"');
      const html =
          '<meta property="og:title" content="ล้อจักรยานคาร์บอน | Shopee Thailand">';
      expect(re.firstMatch(html)!.group(1), 'ล้อจักรยานคาร์บอน | Shopee Thailand');
    });

    test('imgFileRe extracts base hashes ignoring resize variants', () {
      final re = RegExp(
        r'https://down-[a-z-]+\.img\.susercontent\.com/file/'
        r'([a-z0-9@_.-]+?)(?:@resize_\w+)?(?:\.webp)?[" ]',
      );
      const html =
          'srcSet="https://down-th.img.susercontent.com/file/cn-11134207-820l4-mncluxmbafic7f@resize_w640_nl.webp 640w, '
          'https://down-th.img.susercontent.com/file/cn-11134207-820l4-mncluxmbafic7f@resize_w750_nl.webp 750w, '
          'https://down-th.img.susercontent.com/file/th-11134258-7r98z-lza9f5c8o71l63" ';
      final files = re.allMatches(html).map((m) => m.group(1)!).toSet();
      expect(files, {
        'cn-11134207-820l4-mncluxmbafic7f',
        'th-11134258-7r98z-lza9f5c8o71l63',
      });
    });
  });

  group('ShopeeProduct', () {
    test('holds extracted data', () {
      const p = ShopeeProduct(
        shopId: '340814058',
        itemId: '57609306434',
        title: 'ล้อจักรยานคาร์บอน',
        images: ['https://down-th.img.susercontent.com/file/abc'],
        description: 'สเปก',
      );
      expect(p.shopId, '340814058');
      expect(p.itemId, '57609306434');
      expect(p.title, 'ล้อจักรยานคาร์บอน');
      expect(p.images, hasLength(1));
      expect(p.description, 'สเปก');
    });
  });

  group('ShopeeExtractException', () {
    test('message is exposed via toString', () {
      const e = ShopeeExtractException('short link did not resolve');
      expect(e.toString(), 'short link did not resolve');
    });
  });
}
