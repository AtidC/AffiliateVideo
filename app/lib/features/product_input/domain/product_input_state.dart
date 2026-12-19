import '../data/shopee_client_extractor.dart';

class ProductInputState {
  const ProductInputState({
    this.url = '',
    this.brief = '',
    this.format = '9:16',
    this.characterMode = 'ai',
    this.faceConsent = false,
    this.isSubmitting = false,
    this.isExtracting = false,
    this.product,
    this.selectedImageIndexes = const {},
    this.error,
  });

  final String url;
  final String brief;
  final String format;
  final String characterMode; // ai, upload, saved
  final bool faceConsent;
  final bool isSubmitting;
  final bool isExtracting;
  final ShopeeProduct? product;
  final Set<int> selectedImageIndexes;
  final String? error;

  /// Images the user explicitly picked as R2V reference inputs (SPEC §5).
  /// Nothing is auto-selected; an empty selection stays empty.
  List<String> get selectedImages {
    final p = product;
    if (p == null || p.images.isEmpty) return const [];
    final picked = selectedImageIndexes
        .where((i) => i >= 0 && i < p.images.length)
        .toList()
      ..sort();
    return picked.map((i) => p.images[i]).toList();
  }

  ProductInputState copyWith({
    String? url,
    String? brief,
    String? format,
    String? characterMode,
    bool? faceConsent,
    bool? isSubmitting,
    bool? isExtracting,
    ShopeeProduct? product,
    bool clearProduct = false,
    Set<int>? selectedImageIndexes,
    bool clearSelection = false,
    String? error,
    bool clearError = false,
  }) {
    return ProductInputState(
      url: url ?? this.url,
      brief: brief ?? this.brief,
      format: format ?? this.format,
      characterMode: characterMode ?? this.characterMode,
      faceConsent: faceConsent ?? this.faceConsent,
      isSubmitting: isSubmitting ?? this.isSubmitting,
      isExtracting: isExtracting ?? this.isExtracting,
      product: clearProduct ? null : (product ?? this.product),
      selectedImageIndexes: clearSelection
          ? const {}
          : (selectedImageIndexes ?? this.selectedImageIndexes),
      error: clearError ? null : (error ?? this.error),
    );
  }
}
