import 'shopee_extension_bridge.dart';
import 'shopee_extension_bridge_stub.dart'
    if (dart.library.js_interop) 'shopee_extension_bridge_web.dart' as impl;

ShopeeExtensionBridge createShopeeExtensionBridge() =>
    impl.createShopeeExtensionBridge();
