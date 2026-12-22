import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_client.dart';
import '../domain/creative_plan.dart';

class CreativeRepository {
  CreativeRepository(this._api);
  final ApiClient _api;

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
    final data = await _api.post(
      '/v1/projects/$projectId/creative-preview',
      data: {
        'productTitle': productTitle,
        'productFacts': productFacts,
        'unknowns': unknowns,
        'brief': brief,
        'format': format,
        'character': character,
        if (productImages.isNotEmpty) 'productImages': productImages,
      },
    );
    return CreativePlan.fromJson(data);
  }

  Future<Map<String, dynamic>> editComponent({
    required String projectId,
    required String componentId,
    required String content,
    required int expectedVersion,
  }) async {
    return _api.patch(
      '/v1/projects/$projectId/creative-components/$componentId',
      data: {'content': content, 'expectedVersion': expectedVersion},
    );
  }

  Future<CreativePlan> approve(String projectId) async {
    final data = await _api.post('/v1/projects/$projectId/approve');
    return CreativePlan.fromJson(data);
  }
}

final creativeRepositoryProvider = Provider<CreativeRepository>(
  (ref) => CreativeRepository(ref.watch(apiClientProvider)),
);
