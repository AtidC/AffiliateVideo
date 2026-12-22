import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'shopee_image.dart';

/// Extracts Shopee product data (title, images, description) directly from
/// the client. All requests are anonymous - Shopee product pages are public.
///
/// Flow:
/// 1. GET the short link -> parse `{httpUrl:"..."}` to get shopid/itemid.
/// 2. GET the canonical /product/{shopid}/{itemid} page.
/// 3. Parse og:title / og:image / og:description + image hashes from srcSet.
// Files to drop (e.g. video poster images, not product photos).
const excludedHashes = <String>{'th-11134258-7r98z-lza9f5c8o71l63'};

class ShopeeClientExtractor {
  ShopeeClientExtractor({Dio? dio})
    : _dio =
          dio ??
          Dio(
            BaseOptions(
              connectTimeout: const Duration(seconds: 15),
              receiveTimeout: const Duration(seconds: 30),
              headers: const {
                'User-Agent':
                    'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 '
                    '(KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36',
                'Accept':
                    'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
                'Accept-Language': 'th-TH,th;q=0.9,en;q=0.8',
              },
              responseType: ResponseType.plain,
            ),
          );

  final Dio _dio;

  static final RegExp _httpUrlRe = RegExp(r'\{httpUrl:"(.*?)"');
  static final RegExp _itemShopDotRe = RegExp(r'-i\.(\d+)\.(\d+)');
  static final RegExp _itemShopPathRe = RegExp(r'/(\d+)/(\d+)');
  static final RegExp _ogTitleRe = RegExp(
    r'property="og:title" content="([^"]+)"',
  );
  static final RegExp _ogImageRe = RegExp(
    r'property="og:image" content="([^"]+)"',
  );
  static final RegExp _ogDescRe = RegExp(
    r'property="og:description" content="([^"]*)"',
    dotAll: true,
  );
  static final RegExp _imgFileRe = RegExp(
    r'https://down-[a-z-]+\.img\.susercontent\.com/file/'
    r'([a-z0-9@_.-]+?)(?:@resize_\w+)?(?:\.webp)?[" ]',
  );

  Future<ShopeeProduct> extract(String rawUrl) async {
    final resolved = await _resolveShortLink(rawUrl);
    final shopId = _parseShopId(resolved);
    final itemId = _parseItemId(resolved);
    if (shopId == null || itemId == null) {
      throw const ShopeeExtractException('cannot find shopid/itemid in URL');
    }
    return _fetchProduct(shopId, itemId);
  }

  /// Short links return an HTML page whose inline JS carries the real URL in
  /// `{httpUrl:"..."}`. That URL is a JS-only interstitial, so we only use it
  /// to read shopid/itemid and then build the canonical PDP URL.
  Future<String> _resolveShortLink(String rawUrl) async {
    final uri = Uri.tryParse(rawUrl.trim());
    if (uri == null || !uri.isScheme('https')) {
      throw const ShopeeExtractException('invalid URL');
    }
    final isShort = uri.host.toLowerCase() == 's.shopee.co.th';
    if (!isShort) return rawUrl.trim();

    final res = await _dio.get<String>(rawUrl.trim());
    final body = res.data ?? '';
    final m = _httpUrlRe.firstMatch(body);
    if (m == null) {
      throw const ShopeeExtractException('short link did not resolve');
    }
    return m.group(1)!.replaceAll(r'\/', '/').replaceAll(r'\u0026', '&');
  }

  String? _parseShopId(String url) {
    final dot = _itemShopDotRe.firstMatch(url);
    if (dot != null) return dot.group(1);
    final path = _itemShopPathRe.firstMatch(url);
    return path?.group(1);
  }

  String? _parseItemId(String url) {
    final dot = _itemShopDotRe.firstMatch(url);
    if (dot != null) return dot.group(2);
    final path = _itemShopPathRe.firstMatch(url);
    return path?.group(2);
  }

  Future<ShopeeProduct> _fetchProduct(String shopId, String itemId) async {
    final pdpUrl = 'https://shopee.co.th/product/$shopId/$itemId';
    final res = await _dio.get<String>(pdpUrl);
    final html = res.data ?? '';
    if (html.isEmpty) {
      throw const ShopeeExtractException('empty product page');
    }

    final title = _ogTitleRe.firstMatch(html)?.group(1);
    if (title == null) {
      throw const ShopeeExtractException('product page has no og:title');
    }
    final ogImage = _ogImageRe.firstMatch(html)?.group(1);
    final description = _ogDescRe.firstMatch(html)?.group(1);

    final files = _imgFileRe
        .allMatches(html)
        .map((m) => shopeeImageHash(m.group(1)!))
        .where((hash) => hash.isNotEmpty && !excludedHashes.contains(hash))
        .toSet()
        .toList();
    if (ogImage != null) {
      final ogHash = shopeeImageHash(ogImage);
      files.removeWhere((f) => f == ogHash);
      if (ogHash.isNotEmpty && !excludedHashes.contains(ogHash)) {
        files.insert(0, ogHash);
      }
    }
    final media = files
        .map((hash) => ShopeeMedia(hash: hash, url: shopeeImageUrl(hash)))
        .toList();

    return ShopeeProduct(
      shopId: shopId,
      itemId: itemId,
      title: _cleanTitle(title),
      media: media,
      description: description,
    );
  }

  /// og:title carries a " | Shopee Thailand" suffix.
  String _cleanTitle(String raw) {
    final idx = raw.lastIndexOf(' | Shopee Thailand');
    return idx > 0 ? raw.substring(0, idx) : raw;
  }
}

class ShopeeProduct {
  const ShopeeProduct({
    required this.shopId,
    required this.itemId,
    required this.title,
    List<String>? images,
    List<ShopeeMedia>? media,
    this.description,
  }) : _images = images,
       media = media ?? const [];

  final String shopId;
  final String itemId;
  final String title;
  final List<String>? _images;
  final List<ShopeeMedia> media;
  final String? description;

  List<String> get images => _images ?? media.map((item) => item.url).toList();
}

class ShopeeMedia {
  const ShopeeMedia({required this.hash, required this.url});

  final String hash;
  final String url;
}

class ShopeeExtractException implements Exception {
  const ShopeeExtractException(this.message);
  final String message;

  @override
  String toString() => message;
}

final shopeeClientExtractorProvider = Provider<ShopeeClientExtractor>(
  (ref) => ShopeeClientExtractor(),
);
