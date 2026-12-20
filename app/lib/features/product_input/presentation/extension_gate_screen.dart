import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/theme/app_theme.dart';
import '../presentation/product_input_controller.dart'
    show shopeeExtensionBridgeProvider;

/// Web-only overlay: shown on top of the app while the Shopee Extractor
/// extension is not installed. Non-web platforms never see this.
class ExtensionGateOverlay extends ConsumerStatefulWidget {
  const ExtensionGateOverlay({super.key});

  @override
  ConsumerState<ExtensionGateOverlay> createState() =>
      _ExtensionGateOverlayState();
}

class _ExtensionGateOverlayState extends ConsumerState<ExtensionGateOverlay> {
  bool _checking = true;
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
    setState(() => _checking = true);
    try {
      final installed =
          await ref.read(shopeeExtensionBridgeProvider).isInstalled();
      if (!mounted) return;
      setState(() => _checking = false);
      if (!installed) {
        // Auto re-check every 2s; the overlay disappears by itself once the
        // extension appears (the gate in app.dart removes it).
        _pollTimer?.cancel();
        _pollTimer = Timer(const Duration(seconds: 2), _check);
      }
    } catch (_) {
      if (!mounted) return;
      setState(() => _checking = false);
      _pollTimer?.cancel();
      _pollTimer = Timer(const Duration(seconds: 2), _check);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.black54,
      child: Center(
        child: Card(
          margin: const EdgeInsets.all(24),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      const Icon(Icons.extension, color: AppColors.primary),
                      const SizedBox(width: 8),
                      const Expanded(
                        child: Text(
                          'ติดตั้ง Extension ก่อนใช้งานครั้งแรก',
                          style: TextStyle(
                            fontSize: 16,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  const Text(
                    'แอปดึงข้อมูลสินค้าจากหน้า Shopee ที่คุณเปิดค้างไว้ ผ่าน '
                    'AffiliateVideo Shopee Extractor — ติดตั้งครั้งเดียว '
                    'ครั้งต่อไประบบทำงานอัตโนมัติทั้งหมด',
                    style: TextStyle(
                      fontSize: 13,
                      color: AppColors.textMuted,
                      height: 1.5,
                    ),
                  ),
                  const SizedBox(height: 16),
                  const Text(
                    'ขั้นตอนติดตั้ง:',
                    style: TextStyle(fontWeight: FontWeight.w600),
                  ),
                  const SizedBox(height: 8),
                  const _InstallStep(
                    step: 1,
                    text: 'เปิด chrome://extensions ในแท็บใหม่',
                  ),
                  const _InstallStep(
                    step: 2,
                    text: 'เปิด Developer mode (มุมขวาบน)',
                  ),
                  const _InstallStep(
                    step: 3,
                    text: 'กด Load unpacked แล้วเลือกโฟลเดอร์ extension/ '
                        'ของโปรเจกต์',
                  ),
                  const _InstallStep(
                    step: 4,
                    text: 'กลับมาที่แท็บนี้ — กล่องนี้จะหายไปเองเมื่อพบ '
                        'Extension (ตรวจสอบอัตโนมัติทุก 2 วินาที)',
                  ),
                  const SizedBox(height: 16),
                  Row(
                    children: [
                      if (_checking) ...[
                        const SizedBox(
                          width: 14,
                          height: 14,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                        const SizedBox(width: 8),
                        const Text(
                          'กำลังตรวจสอบ...',
                          style: TextStyle(
                            fontSize: 12,
                            color: AppColors.textMuted,
                          ),
                        ),
                      ],
                      const Spacer(),
                      OutlinedButton(
                        onPressed: _check,
                        child: const Text('ตรวจสอบเดี๋ยวนี้'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _InstallStep extends StatelessWidget {
  const _InstallStep({required this.step, required this.text});

  final int step;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 20,
            height: 20,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: AppColors.primary.withValues(alpha: 0.12),
              shape: BoxShape.circle,
            ),
            child: Text(
              '$step',
              style: const TextStyle(
                fontSize: 11,
                fontWeight: FontWeight.w700,
                color: AppColors.primary,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: const TextStyle(fontSize: 13, height: 1.4),
            ),
          ),
        ],
      ),
    );
  }
}
