import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/utils/money_formatter.dart';
import '../data/creative_repository.dart';
import '../domain/creative_plan.dart';

class CreativePreviewState {
  const CreativePreviewState({
    required this.plan,
    this.walletSatang = 25000,
    this.revision = 1,
    this.editedComponents = const {},
    this.componentVersions = const {},
    this.history = const [],
  });

  final CreativePlan plan;
  final int walletSatang;
  final int revision;
  final Set<String> editedComponents;
  final Map<String, int> componentVersions;
  final List<CreativePlan> history;

  int get remainingSatang => walletSatang - plan.estimatedCostSatang;
  bool get canAfford => walletSatang >= plan.estimatedCostSatang;
  bool get canUndo => history.isNotEmpty;

  CreativePreviewState copyWith({
    CreativePlan? plan,
    int? walletSatang,
    int? revision,
    Set<String>? editedComponents,
    Map<String, int>? componentVersions,
    List<CreativePlan>? history,
  }) {
    return CreativePreviewState(
      plan: plan ?? this.plan,
      walletSatang: walletSatang ?? this.walletSatang,
      revision: revision ?? this.revision,
      editedComponents: editedComponents ?? this.editedComponents,
      componentVersions: componentVersions ?? this.componentVersions,
      history: history ?? this.history,
    );
  }
}

class CreativePreviewController extends Notifier<CreativePreviewState> {
  @override
  CreativePreviewState build() =>
      const CreativePreviewState(plan: mockCreativePlan);

  /// Replaces the current plan with one loaded from the backend.
  void loadPlan(CreativePlan plan) {
    state = CreativePreviewState(
      plan: plan,
      revision: plan.revision,
      componentVersions: const {
        'concept': 1,
        'audience': 1,
        'character': 1,
        'visual': 1,
        'hook': 1,
        'script': 1,
        'audio': 1,
        'cta': 1,
      },
    );
  }

  /// Edits exactly one component. Other components keep their content and
  /// version; the previous plan is kept for undo.
  /// When the plan came from the backend, the edit is also sent to the API
  /// and the returned revision replaces the local plan.
  Future<void> editComponent(String key, String value) async {
    final p = state.plan;
    if (p.projectId.isNotEmpty) {
      try {
        final repo = ref.read(creativeRepositoryProvider);
        final result = await repo.editComponent(
          projectId: p.projectId,
          componentId: key,
          content: value,
          expectedVersion: state.componentVersions[key] ?? 1,
        );
        final planJson = result['plan'] as Map<String, dynamic>?;
        final component = result['component'] as Map<String, dynamic>?;
        if (planJson != null) {
          final updated = CreativePlan.fromJson(
            planJson,
            estimatedCostSatang: p.estimatedCostSatang,
          );
          final versions = Map<String, int>.from(state.componentVersions);
          versions[key] = (component?['version'] as num?)?.toInt() ??
              (versions[key] ?? 1) + 1;
          state = state.copyWith(
            plan: updated,
            revision: updated.revision,
            editedComponents: {...state.editedComponents, key},
            componentVersions: versions,
            history: [...state.history, p],
          );
          return;
        }
      } catch (_) {
        // Fall through to the local edit so the UI stays usable offline.
      }
    }
    _editLocally(key, value);
  }

  void _editLocally(String key, String value) {
    final p = state.plan;
    final updated = CreativePlan(
      projectId: p.projectId,
      revision: state.revision + 1,
      status: p.status,
      productTitle: p.productTitle,
      concept: key == 'concept' ? value : p.concept,
      audience: key == 'audience' ? value : p.audience,
      character: key == 'character' ? value : p.character,
      visualDirection: key == 'visual' ? value : p.visualDirection,
      hook: key == 'hook' ? value : p.hook,
      script: key == 'script' ? value : p.script,
      audio: key == 'audio' ? value : p.audio,
      cta: key == 'cta' ? value : p.cta,
      rationale: p.rationale,
      scenes: p.scenes,
      estimatedCostSatang: p.estimatedCostSatang,
      facts: p.facts,
      unknowns: p.unknowns,
    );
    final versions = Map<String, int>.from(state.componentVersions);
    versions[key] = (versions[key] ?? 1) + 1;
    state = state.copyWith(
      plan: updated,
      revision: state.revision + 1,
      editedComponents: {...state.editedComponents, key},
      componentVersions: versions,
      history: [...state.history, p],
    );
  }

  /// Restores the previous plan revision (undo).
  void undo() {
    if (state.history.isEmpty) return;
    final previous = state.history.last;
    final versions = Map<String, int>.from(state.componentVersions);
    for (final key in state.editedComponents) {
      final v = versions[key];
      if (v != null && v > 1) versions[key] = v - 1;
    }
    state = state.copyWith(
      plan: previous,
      revision: previous.revision,
      componentVersions: versions,
      history: state.history.sublist(0, state.history.length - 1),
    );
  }

  String formattedCost() => formatSatang(state.plan.estimatedCostSatang);
  String formattedWallet() => formatSatang(state.walletSatang);
  String formattedRemaining() => formatSatang(state.remainingSatang);
}

final creativePreviewControllerProvider =
    NotifierProvider<CreativePreviewController, CreativePreviewState>(
      CreativePreviewController.new,
    );
