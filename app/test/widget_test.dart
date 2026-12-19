import 'dart:io';

import 'package:affiliate_video/app.dart';
import 'package:affiliate_video/core/network/api_client.dart';
import 'package:affiliate_video/features/creative_preview/data/creative_repository.dart';
import 'package:affiliate_video/features/creative_preview/domain/creative_plan.dart';
import 'package:affiliate_video/features/product_input/data/shopee_client_extractor.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

class _FakeCreativeRepository implements CreativeRepository {
  @override
  Future<CreativePlan> generatePreview({
    required String projectId,
    required String productTitle,
    required List<String> productFacts,
    required List<String> unknowns,
    required String brief,
    required String format,
    required String character,
    List<String> productImages = const [],
  }) async {
    return CreativePlan(
      projectId: projectId,
      revision: 1,
      productTitle: productTitle,
      concept: 'AI concept',
      audience: 'audience',
      character: 'character',
      visualDirection: 'visual',
      hook: 'hook',
      script: 'script',
      audio: 'audio',
      cta: 'cta',
      rationale: 'rationale',
      scenes: const [
        StoryboardScene(
          id: 'scene-01',
          purpose: 'HOOK',
          durationSeconds: 5,
          visualAction: 'action',
          camera: 'camera',
          voiceover: 'voice',
          onScreenText: 'text',
          r2vPrompt: 'prompt',
        ),
      ],
      estimatedCostSatang: 3500,
    );
  }

  @override
  Future<Map<String, dynamic>> editComponent({
    required String projectId,
    required String componentId,
    required String content,
    required int expectedVersion,
  }) async {
    throw ApiException('offline');
  }

  @override
  Future<CreativePlan> approve(String projectId) async {
    throw ApiException('offline');
  }
}

class _FakeShopeeExtractor implements ShopeeClientExtractor {
  @override
  Future<ShopeeProduct> extract(String rawUrl) async {
    return const ShopeeProduct(
      shopId: '123456',
      itemId: '789012',
      title: 'Fake Product',
      images: ['https://down-th.img.susercontent.com/file/abc'],
    );
  }
}

Widget _app() => ProviderScope(
  overrides: [
    creativeRepositoryProvider.overrideWithValue(_FakeCreativeRepository()),
    shopeeClientExtractorProvider.overrideWithValue(_FakeShopeeExtractor()),
  ],
  child: const AffiliateVideoApp(),
);

class _TestHttpOverrides extends HttpOverrides {
  @override
  HttpClient createHttpClient(SecurityContext? context) {
    return super.createHttpClient(context)
      ..badCertificateCallback = (cert, host, port) => true;
  }
}


void main() {
  // The auto-extract preview renders a NetworkImage; stub the HTTP client so
  // widget tests never hit the network.
  setUpAll(() {
    HttpOverrides.global = _TestHttpOverrides();
  });

  testWidgets('Product Input renders and blocks invalid URL', (tester) async {
    await tester.pumpWidget(_app());
    await tester.pumpAndSettle();

    expect(find.text('เริ่มจากสินค้าที่คุณอยากแนะนำ'), findsOneWidget);
    expect(find.text('สร้าง Creative Preview'), findsOneWidget);

    await tester.tap(find.byKey(const Key('createPreviewButton')));
    await tester.pumpAndSettle();

    // Still on Product Input; Creative Preview was not opened.
    expect(find.text('เริ่มจากสินค้าที่คุณอยากแนะนำ'), findsOneWidget);
    expect(find.text('นี่คือไอเดียที่ AI คิดให้คุณ'), findsNothing);
  });

  testWidgets('Valid Shopee URL opens Creative Preview', (tester) async {
    await tester.pumpWidget(_app());
    await tester.pumpAndSettle();

    await tester.enterText(
      find.byKey(const Key('productUrlField')),
      'https://shopee.co.th/product/123456',
    );
    await tester.tap(find.byKey(const Key('createPreviewButton')));
    await tester.pumpAndSettle();

    expect(find.text('นี่คือไอเดียที่ AI คิดให้คุณ'), findsOneWidget);
    expect(find.text('ยืนยันและเริ่ม Generate'), findsOneWidget);
  });
}
