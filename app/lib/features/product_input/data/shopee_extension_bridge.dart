import 'shopee_client_extractor.dart';
import 'shopee_image.dart';

abstract class ShopeeExtensionBridge {
  Stream<ShopeeExtensionSnapshot> connect();
  Future<bool> isInstalled();
  void disconnect();
}

class ShopeeExtensionSnapshot {
  const ShopeeExtensionSnapshot({
    required this.url,
    required this.shopId,
    required this.itemId,
    required this.title,
    required this.description,
    required this.media,
  });

  factory ShopeeExtensionSnapshot.fromJson(Map<String, dynamic> json) {
    final media = (json['media'] as List<dynamic>? ?? const [])
        .whereType<Map>()
        .map(
          (item) =>
              ShopeeExtensionMedia.fromJson(Map<String, dynamic>.from(item)),
        )
        .toList();
    return ShopeeExtensionSnapshot(
      url: json['url'] as String,
      shopId: json['shopId'] as String,
      itemId: json['itemId'] as String,
      title: json['title'] as String,
      description: json['description'] as String? ?? '',
      media: media,
    );
  }

  final String url;
  final String shopId;
  final String itemId;
  final String title;
  final String description;
  final List<ShopeeExtensionMedia> media;

  ShopeeProduct toProduct() {
    final resolved = media
        .map((item) {
          final hash = shopeeImageHash(item.hash.isNotEmpty ? item.hash : item.url);
          if (hash.isEmpty) return null;
          return ShopeeMedia(hash: hash, url: shopeeImageUrl(hash));
        })
        .whereType<ShopeeMedia>()
        .toList();
    return ShopeeProduct(
      shopId: shopId,
      itemId: itemId,
      title: _cleanTitle(title),
      media: resolved,
      description: description.isEmpty ? null : description,
    );
  }

  String _cleanTitle(String value) {
    const suffix = ' | Shopee Thailand';
    final index = value.lastIndexOf(suffix);
    return index > 0 ? value.substring(0, index) : value;
  }
}

class ShopeeExtensionMedia {
  const ShopeeExtensionMedia({required this.hash, this.url = ''});

  factory ShopeeExtensionMedia.fromJson(Map<String, dynamic> json) {
    return ShopeeExtensionMedia(
      hash: json['hash'] as String? ?? '',
      url: json['url'] as String? ?? '',
    );
  }

  final String hash;
  final String url;
}
