import 'dart:async';

import 'shopee_extension_bridge.dart';

ShopeeExtensionBridge createShopeeExtensionBridge() =>
    const StubShopeeExtensionBridge();

class StubShopeeExtensionBridge implements ShopeeExtensionBridge {
  const StubShopeeExtensionBridge();

  @override
  Stream<ShopeeExtensionSnapshot> connect() => const Stream.empty();

  // Non-web platforms have no Chrome extension concept; treat as installed
  // so the install gate never blocks Android/iOS.
  @override
  Future<bool> isInstalled() async => true;

  @override
  void disconnect() {}
}
