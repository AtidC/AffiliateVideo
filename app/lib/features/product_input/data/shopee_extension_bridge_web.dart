import 'dart:async';
import 'dart:convert';
import 'dart:js_interop';

import 'shopee_extension_bridge.dart';

const _extensionId = 'gbkdockifbppejanoafjbkimglplbddg';

@JS('shopeeExtensionBridge')
external _ShopeeExtensionBridgeJs get _extensionBridge;

extension type _ShopeeExtensionBridgeJs(JSObject _) implements JSObject {
  external void connect(JSString extensionId, JSFunction callback);
  external void disconnect();
  external void checkInstalled(JSString extensionId, JSFunction callback);
}

ShopeeExtensionBridge createShopeeExtensionBridge() =>
    WebShopeeExtensionBridge();

class WebShopeeExtensionBridge implements ShopeeExtensionBridge {
  @override
  Future<bool> isInstalled() {
    final completer = Completer<bool>();
    final callback = ((JSString json) {
      if (completer.isCompleted) return;
      try {
        final message = jsonDecode(json.toDart) as Map<String, dynamic>;
        completer.complete(message['installed'] == true);
      } catch (_) {
        completer.complete(false);
      }
    }).toJS;
    _extensionBridge.checkInstalled(_extensionId.toJS, callback);
    return completer.future;
  }

  @override
  Stream<ShopeeExtensionSnapshot> connect() {
    late final StreamController<ShopeeExtensionSnapshot> controller;
    controller = StreamController.broadcast(
      onListen: () {
        final callback = ((JSString json) {
          if (controller.isClosed) return;
          try {
            final message =
                jsonDecode(json.toDart) as Map<String, dynamic>;
            if (message['type'] == 'ERROR') {
              controller.addError(
                ShopeeExtensionException(message['error'] as String),
              );
              return;
            }
            final snapshot =
                message['snapshot'] as Map<String, dynamic>;
            controller.add(
              ShopeeExtensionSnapshot.fromJson(snapshot),
            );
          } catch (error) {
            controller.addError(error);
          }
        }).toJS;
        _extensionBridge.connect(_extensionId.toJS, callback);
      },
      onCancel: disconnect,
    );
    return controller.stream;
  }

  @override
  void disconnect() {
    _extensionBridge.disconnect();
  }
}

class ShopeeExtensionException implements Exception {
  const ShopeeExtensionException(this.message);

  final String message;

  @override
  String toString() => message;
}
