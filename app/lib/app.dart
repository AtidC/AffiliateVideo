import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'core/router/app_router.dart';
import 'core/theme/app_theme.dart';
import 'features/product_input/presentation/extension_gate_screen.dart';
import 'features/product_input/presentation/product_input_controller.dart'
    show shopeeExtensionBridgeProvider;

class AffiliateVideoApp extends StatelessWidget {
  const AffiliateVideoApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp.router(
      title: 'AffiliateVideo',
      theme: buildAppTheme(),
      routerConfig: appRouter,
      // First-run gate: blocks every route until the Shopee Extractor
      // extension is present (web only; other platforms pass instantly).
      builder: (context, child) => ExtensionGate(child: child!),
      debugShowCheckedModeBanner: false,
    );
  }
}

/// Web-only first-run gate: checks for the Shopee Extractor extension and
/// blocks navigation until it is installed. Android/iOS skip this entirely.
class ExtensionGate extends ConsumerStatefulWidget {
  const ExtensionGate({super.key, required this.child});

  final Widget child;

  @override
  ConsumerState<ExtensionGate> createState() => _ExtensionGateState();
}

class _ExtensionGateState extends ConsumerState<ExtensionGate> {
  bool? _installed;
  Timer? _pollTimer;

  @override
  void initState() {
    super.initState();
    _check();
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    super.dispose();
  }

  Future<void> _check() async {
    try {
      final installed =
          await ref.read(shopeeExtensionBridgeProvider).isInstalled();
      if (!mounted) return;
      setState(() => _installed = installed);
      if (!installed) {
        // Re-check every 2s so the app unlocks itself as soon as the user
        // finishes installing the extension (no manual refresh needed).
        _pollTimer?.cancel();
        _pollTimer = Timer(const Duration(seconds: 2), _check);
      }
    } catch (_) {
      if (!mounted) return;
      setState(() => _installed = false);
      _pollTimer?.cancel();
      _pollTimer = Timer(const Duration(seconds: 2), _check);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_installed == null) {
      return const Scaffold(body: Center(child: CircularProgressIndicator()));
    }
    if (_installed!) return widget.child;
    // Overlay: keep the app underneath but show install steps on top.
    return Stack(
      children: [
        widget.child,
        const Positioned.fill(child: ExtensionGateOverlay()),
      ],
    );
  }
}
