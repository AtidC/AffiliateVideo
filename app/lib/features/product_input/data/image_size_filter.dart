import 'dart:async';

import 'package:flutter/widgets.dart';

import 'shopee_client_extractor.dart';

const int minProductImageSize = 300;

final Map<String, Future<Size?>> _sizeCache = {};

Future<Size?> _loadImageSize(String url) {
  final cached = _sizeCache[url];
  if (cached != null) return cached;
  final future = _resolveImageSize(url);
  _sizeCache[url] = future;
  return future;
}

Future<Size?> _resolveImageSize(String url) {
  final completer = Completer<Size?>();
  ImageStream? stream;
  ImageStreamListener? listener;

  void finish(Size? size) {
    if (completer.isCompleted) return;
    completer.complete(size);
    final activeStream = stream;
    final activeListener = listener;
    if (activeStream != null && activeListener != null) {
      activeStream.removeListener(activeListener);
    }
  }

  try {
    stream = NetworkImage(url).resolve(ImageConfiguration.empty);
    listener = ImageStreamListener(
      (info, _) => finish(
        Size(info.image.width.toDouble(), info.image.height.toDouble()),
      ),
      onError: (_, _) => finish(null),
    );
    stream.addListener(listener);
  } catch (_) {
    finish(null);
  }

  return completer.future.timeout(
    const Duration(seconds: 10),
    onTimeout: () {
      final activeStream = stream;
      final activeListener = listener;
      if (activeStream != null && activeListener != null) {
        activeStream.removeListener(activeListener);
      }
      return null;
    },
  );
}

Future<bool> _isImageAtLeast(String url, int minSize) async {
  final size = await _loadImageSize(url);
  // Keep images whose dimensions cannot be determined (e.g. transient
  // network errors) instead of silently dropping valid product images.
  if (size == null) return true;
  return size.width >= minSize && size.height >= minSize;
}

Future<ShopeeProduct> filterProductImages(
  ShopeeProduct product, {
  int minSize = minProductImageSize,
}) async {
  final images = product.images;
  if (images.isEmpty) return product;

  final keep = await Future.wait(
    images.map((url) => _isImageAtLeast(url, minSize)),
  );
  final filtered = <String>[];
  for (var i = 0; i < images.length; i++) {
    if (keep[i]) filtered.add(images[i]);
  }
  if (filtered.length == images.length) return product;

  final kept = filtered.toSet();
  return ShopeeProduct(
    shopId: product.shopId,
    itemId: product.itemId,
    title: product.title,
    images: filtered,
    media: product.media.where((item) => kept.contains(item.url)).toList(),
    description: product.description,
  );
}
