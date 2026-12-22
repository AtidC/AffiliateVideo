import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_client.dart';
import '../../../core/utils/validators.dart';
import '../../creative_preview/data/creative_repository.dart';
import '../../creative_preview/presentation/creative_preview_controller.dart';
import '../data/image_size_filter.dart';
import '../data/shopee_client_extractor.dart';
import '../data/shopee_extension_bridge.dart';
import '../data/shopee_extension_bridge_factory.dart';
import '../domain/product_input_state.dart';

/// Shared bridge provider (web: real chrome.runtime bridge; other platforms:
/// stub that reports the extension as installed).
final shopeeExtensionBridgeProvider = Provider<ShopeeExtensionBridge>(
  (ref) => createShopeeExtensionBridge(),
);

class ProductInputController extends Notifier<ProductInputState> {
  Timer? _debounce;
  StreamSubscription<ShopeeExtensionSnapshot>? _extensionSubscription;
  int _extractSeq = 0;
  late final TextEditingController _urlController = TextEditingController();
  late final ShopeeExtensionBridge _extensionBridge;

  @override
  ProductInputState build() {
    _extensionBridge = ref.read(shopeeExtensionBridgeProvider);
    ref.onDispose(() {
      _debounce?.cancel();
      _extensionSubscription?.cancel();
      _extensionBridge.disconnect();
      _urlController.dispose();
    });
    _extensionSubscription = _extensionBridge.connect().listen(
      _applyExtensionSnapshot,
      onError: (Object error) {
        state = state.copyWith(
          error:
              'ไม่สามารถเชื่อมต่อ Chrome Extension: ${error.toString()}',
        );
      },
    );
    return const ProductInputState();
  }

  TextEditingController get urlController => _urlController;

  void _applyExtensionSnapshot(ShopeeExtensionSnapshot snapshot) {
    final seq = ++_extractSeq;
    _debounce?.cancel();
    _urlController.text = snapshot.url;
    _urlController.selection = TextSelection.collapsed(
      offset: snapshot.url.length,
    );
    final product = snapshot.toProduct();
    state = state.copyWith(
      url: snapshot.url,
      product: product,
      isExtracting: true,
      clearError: true,
      clearSelection: true,
    );
    unawaited(
      filterProductImages(product).then((filtered) {
        if (seq != _extractSeq) return;
        state = state.copyWith(product: filtered, isExtracting: false);
      }),
    );
  }

  void setUrl(String value) {
    state = state.copyWith(url: value, clearError: true);
    _debounce?.cancel();
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      state = state.copyWith(clearProduct: true);
      return;
    }
    final urlError = validateProductUrl(trimmed);
    if (urlError != null) return;
    // Auto-extract as soon as a valid URL is pasted/typed.
    _debounce = Timer(const Duration(milliseconds: 600), () {
      _extractProduct(trimmed);
    });
  }

  /// Hides the keyboard (called once extraction starts).
  void dismissKeyboard() {
    FocusManager.instance.primaryFocus?.unfocus();
  }

  /// Fetches product data from Shopee in the background and stores it in
  /// state. Stale responses (user edited the URL meanwhile) are discarded.
  Future<void> _extractProduct(String url) async {
    final seq = ++_extractSeq;
    state = state.copyWith(isExtracting: true, clearError: true);
    try {
      final extractor = ref.read(shopeeClientExtractorProvider);
      final product = await filterProductImages(await extractor.extract(url));
      if (seq != _extractSeq) return;
      state = state.copyWith(product: product, isExtracting: false);
    } on ShopeeExtractException catch (e) {
      if (seq != _extractSeq) return;
      state = state.copyWith(
        isExtracting: false,
        clearProduct: true,
        error: 'ดึงข้อมูลสินค้าไม่สำเร็จ: ${e.message}',
      );
    } on DioException catch (_) {
      if (seq != _extractSeq) return;
      state = state.copyWith(
        isExtracting: false,
        clearProduct: true,
        error: 'เชื่อมต่อ Shopee ไม่สำเร็จ กรุณาตรวจสอบอินเทอร์เน็ตแล้วลองอีกครั้ง',
      );
    } catch (_) {
      if (seq != _extractSeq) return;
      state = state.copyWith(
        isExtracting: false,
        clearProduct: true,
        error: 'ดึงข้อมูลสินค้าไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
    }
  }

  void setBrief(String value) => state = state.copyWith(brief: value);
  void setFormat(String value) => state = state.copyWith(format: value);
  void setCharacterMode(String value) =>
      state = state.copyWith(characterMode: value);
  void setFaceConsent(bool value) => state = state.copyWith(faceConsent: value);

  /// Toggles an image as an R2V reference input (SPEC §5).
  void toggleImage(int index) {
    final selection = {...state.selectedImageIndexes};
    if (!selection.remove(index)) selection.add(index);
    state = state.copyWith(selectedImageIndexes: selection);
  }

  /// Validates the form and requests a Creative Preview from the backend.
  /// Returns true when a plan was loaded and the preview screen can open.
  Future<bool> submit() async {
    final urlError = validateProductUrl(state.url);
    if (urlError != null) {
      state = state.copyWith(error: urlError);
      return false;
    }
    if (state.characterMode == 'upload' && !state.faceConsent) {
      state = state.copyWith(
        error: 'กรุณายืนยันสิทธิ์การใช้รูปภาพก่อนดำเนินการ',
      );
      return false;
    }
    state = state.copyWith(isSubmitting: true, clearError: true);
    try {
      // Reuse the auto-extracted product; extract on demand if missing.
      final product =
          state.product ??
          await ref.read(shopeeClientExtractorProvider).extract(state.url);
      final repo = ref.read(creativeRepositoryProvider);
      final projectId = 'p-${DateTime.now().millisecondsSinceEpoch}';
      final plan = await repo.generatePreview(
        projectId: projectId,
        productTitle: product.title,
        productFacts: [
          if (product.description != null && product.description!.isNotEmpty)
            'description: ${product.description}',
        ],
        unknowns: const [],
        brief: state.brief,
        format: state.format,
        character: state.characterMode == 'ai' ? 'AI-designed character' : '',
        productImages: state.selectedImages,
      );
      ref.read(creativePreviewControllerProvider.notifier).loadPlan(plan);
      state = state.copyWith(isSubmitting: false);
      return true;
    } on ShopeeExtractException catch (e) {
      state = state.copyWith(isSubmitting: false, error: 'ดึงข้อมูลสินค้าไม่สำเร็จ: ${e.message}');
      return false;
    } on DioException catch (_) {
      state = state.copyWith(
        isSubmitting: false,
        error: 'เชื่อมต่อ Shopee ไม่สำเร็จ กรุณาตรวจสอบอินเทอร์เน็ตแล้วลองอีกครั้ง',
      );
      return false;
    } on ApiException catch (e) {
      state = state.copyWith(isSubmitting: false, error: _friendly(e));
      return false;
    } catch (_) {
      state = state.copyWith(
        isSubmitting: false,
        error: 'สร้าง Creative Preview ไม่สำเร็จ กรุณาลองอีกครั้ง',
      );
      return false;
    }
  }

  String _friendly(ApiException e) {
    switch (e.code) {
      case 'provider_not_configured':
        return 'ยังไม่ได้ตั้งค่า Creative AI (DeepSeek) กรุณาตั้งค่า DEEPSEEK_API_KEY';
      case 'invalid_creative_output':
        return 'AI ส่งผลลัพธ์ไม่ถูกต้อง กรุณาลองอีกครั้ง';
      default:
        return e.message;
    }
  }
}

final productInputControllerProvider =
    NotifierProvider<ProductInputController, ProductInputState>(
      ProductInputController.new,
    );
