const String shopeeImageBaseUrl = 'https://cf.shopee.co.th/file/';

/// Extracts the base image hash from a Shopee image URL or hash.
/// Examples:
///   https://down-th.img.susercontent.com/file/th-abc@resize_w1080_nl.webp
///   https://down-th.img.susercontent.com/file/th-abc.webp
///   th-abc
/// all become `th-abc`.
String shopeeImageHash(String value) {
  final withoutQuery = value.split(RegExp(r'[?#]')).first;
  const marker = '/file/';
  final index = withoutQuery.lastIndexOf(marker);
  final afterFile = index >= 0
      ? withoutQuery.substring(index + marker.length)
      : withoutQuery;
  return afterFile.replaceFirst(RegExp(r'@.*$'), '').replaceFirst(
    RegExp(r'\.webp$', caseSensitive: false),
    '',
  );
}

/// Builds the App-facing Shopee image URL from a hash or any Shopee image URL.
/// `resize` is the suffix after `@resize_`, e.g. `w238_nl` or `w1080_nl`.
String shopeeImageUrl(String hashOrUrl, {String? resize}) {
  final hash = shopeeImageHash(hashOrUrl);
  final suffix = resize == null ? '' : '@resize_$resize';
  return '$shopeeImageBaseUrl$hash$suffix.webp';
}
