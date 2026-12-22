import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_client.dart';

class GenerationSceneView {
  const GenerationSceneView({
    required this.sceneId,
    required this.status,
    this.outputUri,
    this.errorMessage,
  });

  factory GenerationSceneView.fromJson(Map<String, dynamic> json) =>
      GenerationSceneView(
        sceneId: json['sceneId'] as String? ?? '',
        status: json['status'] as String? ?? 'queued',
        outputUri: json['outputUri'] as String?,
        errorMessage: json['errorMessage'] as String?,
      );

  final String sceneId;
  final String status;
  final String? outputUri;
  final String? errorMessage;
}

class GenerationRunView {
  const GenerationRunView({
    required this.id,
    required this.status,
    required this.estimateSatang,
    required this.actualSatang,
    required this.scenes,
  });

  factory GenerationRunView.fromJson(Map<String, dynamic> json) {
    final run = json['run'] as Map<String, dynamic>? ?? const {};
    final scenes = (json['scenes'] as List<dynamic>? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(GenerationSceneView.fromJson)
        .toList();
    return GenerationRunView(
      id: run['id'] as String? ?? '',
      status: run['status'] as String? ?? 'queued',
      estimateSatang: (run['estimate'] as num?)?.toInt() ?? 0,
      actualSatang: (run['actual'] as num?)?.toInt() ?? 0,
      scenes: scenes,
    );
  }

  final String id;
  final String status;
  final int estimateSatang;
  final int actualSatang;
  final List<GenerationSceneView> scenes;
}

class GenerationRepository {
  GenerationRepository(this._api);
  final ApiClient _api;

  Future<GenerationRunView> confirmAndGenerate({
    required String projectId,
    required int planRevision,
    required String idempotencyKey,
    required String aspectRatio,
    required String resolution,
    required bool generateAudio,
    required List<Map<String, String>> references,
  }) async {
    final data = await _api.post(
      '/v1/projects/$projectId/confirm-and-generate',
      data: {
        'planRevision': planRevision,
        'idempotencyKey': idempotencyKey,
        'aspectRatio': aspectRatio,
        'resolution': resolution,
        'generateAudio': generateAudio,
        'references': references,
      },
    );
    return GenerationRunView.fromJson({'run': data, 'scenes': const []});
  }

  Future<GenerationRunView> getRun(String runId) async {
    return GenerationRunView.fromJson(await _api.get('/v1/generation-runs/$runId'));
  }

  Future<GenerationRunView> pollRun(String runId) async {
    return GenerationRunView.fromJson(
      await _api.post('/v1/generation-runs/$runId/poll'),
    );
  }

  Future<GenerationRunView> retryScene(String runId, String sceneId) async {
    return GenerationRunView.fromJson(
      await _api.post('/v1/generation-runs/$runId/scenes/$sceneId/retry'),
    );
  }
}

final generationRepositoryProvider = Provider<GenerationRepository>(
  (ref) => GenerationRepository(ref.watch(apiClientProvider)),
);
