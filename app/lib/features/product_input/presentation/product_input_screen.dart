import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/theme/app_theme.dart';
import '../../../core/utils/validators.dart';
import '../data/shopee_image.dart';
import 'product_input_controller.dart';

class ProductInputScreen extends ConsumerWidget {
  const ProductInputScreen({super.key});

  /// Full-screen gallery viewer with swipe navigation and selection toggle.
  void _openImageGallery(
    BuildContext context,
    List<String> images, {
    required int initialIndex,
  }) {
    Navigator.of(context).push(
      PageRouteBuilder(
        opaque: false,
        barrierColor: Colors.black,
        pageBuilder: (_, _, _) =>
            _ImageGalleryPage(images: images, initialIndex: initialIndex),
        transitionsBuilder: (_, animation, _, child) =>
            FadeTransition(opacity: animation, child: child),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(productInputControllerProvider);
    final controller = ref.read(productInputControllerProvider.notifier);

    return Scaffold(
      appBar: AppBar(title: const Text('สร้างวิดีโอใหม่')),
      body: SafeArea(
        // SelectionArea lets users select and copy any text on this screen
        // (long-press on mobile, drag or right-click on web/desktop).
        child: SelectionArea(
          child: ListView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 120),
            children: [
              //TODO : ถ้าตรวจพบว่า ไม่มี extension. ให้ แจ้งเตือนให้ ติดตั้ง extension. ตรงนี้
              const SizedBox(height: 16),
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        'วางลิงก์สินค้า (Shopee TH)',
                        style: TextStyle(fontWeight: FontWeight.w600),
                      ),
                      const SizedBox(height: 8),
                      TextField(
                        key: const Key('productUrlField'),
                        controller: controller.urlController,
                        onChanged: (value) {
                          controller.setUrl(value);
                          // A pasted URL is complete text; start extraction and
                          // dismiss the keyboard right away.
                          final trimmed = value.trim();
                          if (validateProductUrl(trimmed) == null) {
                            controller.dismissKeyboard();
                          }
                        },
                        keyboardType: TextInputType.url,
                        decoration: const InputDecoration(
                          hintText: 'https://shopee.co.th/...',
                        ),
                      ),
                      if (state.isExtracting) ...[
                        const SizedBox(height: 12),
                        const Row(
                          children: [
                            SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            ),
                            SizedBox(width: 8),
                            Text('กำลังดึงข้อมูลสินค้า...'),
                          ],
                        ),
                      ],
                      if (state.product != null) ...[
                        const SizedBox(height: 12),
                        Container(
                          key: const Key('productPreviewCard'),
                          padding: const EdgeInsets.all(12),
                          decoration: BoxDecoration(
                            color: AppColors.surface,
                            borderRadius: BorderRadius.circular(8),
                            border: Border.all(
                              color: AppColors.textMuted.withValues(alpha: 0.2),
                            ),
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                state.product!.title,
                                style: const TextStyle(
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                              if (state.product!.description != null &&
                                  state.product!.description!.isNotEmpty) ...[
                                const SizedBox(height: 6),
                                Text(
                                  state.product!.description!,
                                  maxLines: 6,
                                  overflow: TextOverflow.ellipsis,
                                  style: const TextStyle(
                                    fontSize: 12,
                                    color: AppColors.textMuted,
                                  ),
                                ),
                              ],
                              const SizedBox(height: 10),
                              Text(
                                'รูปสินค้า ${state.product!.images.length} รูป'
                                ' — แตะเพื่อเลือกรูปที่ใช้ทำวิดีโอ',
                                style: const TextStyle(
                                  fontSize: 12,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                              const SizedBox(height: 8),
                              GridView.builder(
                                shrinkWrap: true,
                                physics: const NeverScrollableScrollPhysics(),
                                gridDelegate:
                                    const SliverGridDelegateWithFixedCrossAxisCount(
                                      crossAxisCount: 4,
                                      mainAxisSpacing: 6,
                                      crossAxisSpacing: 6,
                                    ),
                                itemCount: state.product!.images.length,
                                itemBuilder: (context, index) {
                                  final selected = state.selectedImageIndexes
                                      .contains(index);
                                  return GestureDetector(
                                    onTap: () => _openImageGallery(
                                      context,
                                      state.product!.images,
                                      initialIndex: index,
                                    ),
                                    child: Stack(
                                      children: [
                                        ClipRRect(
                                          borderRadius: BorderRadius.circular(
                                            6,
                                          ),
                                          child: Image.network(
                                            shopeeImageUrl(
                                              state.product!.images[index],
                                            ),
                                            fit: BoxFit.cover,
                                            width: double.infinity,
                                            height: double.infinity,
                                            errorBuilder: (_, _, _) =>
                                                Container(
                                                  color: AppColors.textMuted
                                                      .withValues(alpha: 0.1),
                                                ),
                                          ),
                                        ),
                                        if (selected)
                                          Container(
                                            decoration: BoxDecoration(
                                              borderRadius:
                                                  BorderRadius.circular(6),
                                              border: Border.all(
                                                color: AppColors.primary,
                                                width: 2.5,
                                              ),
                                            ),
                                          ),
                                        Positioned(
                                          top: 4,
                                          right: 4,
                                          child: Icon(
                                            selected
                                                ? Icons.check_circle
                                                : Icons.radio_button_unchecked,
                                            size: 18,
                                            color: selected
                                                ? AppColors.primary
                                                : Colors.white,
                                            shadows: const [
                                              Shadow(blurRadius: 4),
                                            ],
                                          ),
                                        ),
                                      ],
                                    ),
                                  );
                                },
                              ),
                            ],
                          ),
                        ),
                      ],
                      const SizedBox(height: 16),
                      const Text(
                        'อยากบอกอะไรกับ AI เพิ่มเติมไหม? (ไม่บังคับ)',
                        style: TextStyle(fontWeight: FontWeight.w600),
                      ),
                      const SizedBox(height: 8),
                      TextField(
                        onChanged: controller.setBrief,
                        maxLines: 3,
                        decoration: const InputDecoration(
                          hintText: 'เช่น อยากได้คลิปแนวรีวิวจริงใจ ไม่ขายตรง',
                        ),
                      ),
                      const SizedBox(height: 16),
                      const Text(
                        'รูปแบบวิดีโอ',
                        style: TextStyle(fontWeight: FontWeight.w600),
                      ),
                      const SizedBox(height: 8),
                      Wrap(
                        spacing: 8,
                        children: [
                          for (final f in const ['9:16', '1:1', '16:9'])
                            ChoiceChip(
                              label: Text(f),
                              selected: state.format == f,
                              onSelected: (_) => controller.setFormat(f),
                            ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 16),
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        'กำหนดใบหน้าตัวละคร (Character)',
                        style: TextStyle(fontWeight: FontWeight.w600),
                      ),
                      const SizedBox(height: 8),
                      RadioGroup<String>(
                        groupValue: state.characterMode,
                        onChanged: (v) => controller.setCharacterMode(v!),
                        child: Column(
                          children: [
                            const RadioListTile<String>(
                              contentPadding: EdgeInsets.zero,
                              value: 'ai',
                              title: Text('ให้ AI ออกแบบตัวละครให้'),
                            ),
                            const RadioListTile<String>(
                              contentPadding: EdgeInsets.zero,
                              value: 'upload',
                              title: Text('ใช้รูปใบหน้าของฉัน'),
                            ),
                            if (state.characterMode == 'upload')
                              CheckboxListTile(
                                contentPadding: EdgeInsets.zero,
                                value: state.faceConsent,
                                onChanged: (v) =>
                                    controller.setFaceConsent(v ?? false),
                                title: const Text(
                                  'ฉันมีสิทธิ์ใช้รูปภาพนี้ และยินยอมให้นำไปประมวลผลเพื่อสร้างตัวละคร',
                                ),
                              ),
                            const RadioListTile<String>(
                              contentPadding: EdgeInsets.zero,
                              value: 'saved',
                              title: Text('เลือก Character ที่บันทึกไว้'),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              if (state.error != null) ...[
                const SizedBox(height: 12),
                Text(
                  state.error!,
                  style: const TextStyle(color: AppColors.danger),
                ),
              ],
            ],
          ),
        ),
      ),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: FilledButton(
            key: const Key('createPreviewButton'),
            onPressed: state.isSubmitting
                ? null
                : () async {
                    final ok = await controller.submit();
                    if (ok && context.mounted) context.push('/creative');
                  },
            child: state.isSubmitting
                ? const SizedBox(
                    height: 20,
                    width: 20,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Text('สร้าง Creative Preview'),
          ),
        ),
      ),
    );
  }
}

/// Full-screen image gallery: swipe between product images, tap the check
/// button to toggle the image as an R2V reference input.
class _ImageGalleryPage extends ConsumerStatefulWidget {
  const _ImageGalleryPage({required this.images, required this.initialIndex});

  final List<String> images;
  final int initialIndex;

  @override
  ConsumerState<_ImageGalleryPage> createState() => _ImageGalleryPageState();
}

class _ImageGalleryPageState extends ConsumerState<_ImageGalleryPage> {
  late final PageController _pageCtrl;
  late int _index;

  @override
  void initState() {
    super.initState();
    _index = widget.initialIndex;
    _pageCtrl = PageController(initialPage: widget.initialIndex);
  }

  @override
  void dispose() {
    _pageCtrl.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final selectedIndexes = ref.watch(
      productInputControllerProvider.select((s) => s.selectedImageIndexes),
    );
    final isSelected = selectedIndexes.contains(_index);
    return Scaffold(
      backgroundColor: Colors.black,
      appBar: AppBar(
        backgroundColor: Colors.black,
        foregroundColor: Colors.white,
        title: Text('${_index + 1} / ${widget.images.length}'),
        actions: [
          IconButton(
            icon: Icon(
              isSelected ? Icons.check_circle : Icons.add_circle_outline,
              color: isSelected
                  ? Theme.of(context).colorScheme.primary
                  : Colors.white,
            ),
            tooltip: 'เลือกรูปนี้เป็น reference',
            onPressed: () {
              ref
                  .read(productInputControllerProvider.notifier)
                  .toggleImage(_index);
            },
          ),
        ],
      ),
      body: PageView.builder(
        controller: _pageCtrl,
        itemCount: widget.images.length,
        onPageChanged: (i) => setState(() => _index = i),
        itemBuilder: (context, i) => _ZoomableImage(
          imageUrl: shopeeImageUrl(widget.images[i]),
          onSwipeLeft: () {
            if (_index < widget.images.length - 1) {
              _pageCtrl.nextPage(
                duration: const Duration(milliseconds: 250),
                curve: Curves.easeOut,
              );
            }
          },
          onSwipeRight: () {
            if (_index > 0) {
              _pageCtrl.previousPage(
                duration: const Duration(milliseconds: 250),
                curve: Curves.easeOut,
              );
            }
          },
        ),
      ),
    );
  }
}

/// InteractiveViewer that owns all gestures on its page. Pinch always zooms.
/// Horizontal drags at scale 1.0 trigger page changes; when zoomed in they
/// pan the image instead.
class _ZoomableImage extends StatefulWidget {
  const _ZoomableImage({
    required this.imageUrl,
    required this.onSwipeLeft,
    required this.onSwipeRight,
  });

  final String imageUrl;
  final VoidCallback onSwipeLeft;
  final VoidCallback onSwipeRight;

  @override
  State<_ZoomableImage> createState() => _ZoomableImageState();
}

class _ZoomableImageState extends State<_ZoomableImage> {
  final TransformationController _transform = TransformationController();
  TapDownDetails? _doubleTapDetails;

  bool get _isZoomed => _transform.value.getMaxScaleOnAxis() > 1.01;

  void _handleScaleEnd(ScaleEndDetails details) {
    // Snap back to 1.0 when zoomed out below the minimum.
    if (_transform.value.getMaxScaleOnAxis() < 0.9) {
      _transform.value = Matrix4.identity();
    }
  }

  void _handleDoubleTap() {
    final position = _doubleTapDetails?.localPosition;
    if (_isZoomed) {
      _transform.value = Matrix4.identity();
    } else if (position != null) {
      const scale = 2.5;
      _transform.value = Matrix4.identity()
        ..translateByDouble(
          -position.dx * (scale - 1),
          -position.dy * (scale - 1),
          0,
          1,
        )
        ..scaleByDouble(scale, scale, 1, 1);
    }
  }

  @override
  void dispose() {
    _transform.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onDoubleTapDown: (details) => _doubleTapDetails = details,
      onDoubleTap: _handleDoubleTap,
      onHorizontalDragEnd: (details) {
        if (_isZoomed) return;
        final v = details.primaryVelocity ?? 0;
        if (v < -200) widget.onSwipeLeft();
        if (v > 200) widget.onSwipeRight();
      },
      child: InteractiveViewer(
        transformationController: _transform,
        maxScale: 5,
        minScale: 0.5,
        panEnabled: true,
        scaleEnabled: true,
        onInteractionEnd: _handleScaleEnd,
        child: Center(
          child: Image.network(
            widget.imageUrl,
            fit: BoxFit.contain,
            errorBuilder: (_, _, _) =>
                const Icon(Icons.broken_image, color: Colors.white24, size: 64),
          ),
        ),
      ),
    );
  }
}
