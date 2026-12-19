import 'package:affiliate_video/features/creative_preview/domain/creative_plan.dart';
import 'package:affiliate_video/features/creative_preview/presentation/creative_preview_controller.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('CreativePlan.fromJson parses backend plan', () {
    final plan = CreativePlan.fromJson({
      'schemaVersion': '1.4',
      'projectId': 'p1',
      'revision': 2,
      'status': 'draft',
      'product': {
        'facts': ['title: Serum'],
        'unknowns': ['brand'],
      },
      'audience': 'working adults',
      'concept': 'morning routine',
      'character': 'natural look',
      'visualDirection': 'warm light',
      'hook': 'hook',
      'script': 'script',
      'audio': 'acoustic',
      'cta': 'see details',
      'rationale': 'why',
      'scenes': [
        {
          'sceneId': 'scene-01',
          'durationSeconds': 5,
          'purpose': 'hook',
          'visualAction': 'open curtain',
          'camera': 'close-up',
          'voiceover': 'morning',
          'onScreenText': 'problem',
          'r2vPrompt': 'product on table',
        },
      ],
    }, estimatedCostSatang: 11000);

    expect(plan.projectId, 'p1');
    expect(plan.revision, 2);
    expect(plan.concept, 'morning routine');
    expect(plan.facts, ['title: Serum']);
    expect(plan.unknowns, ['brand']);
    expect(plan.scenes.single.id, 'scene-01');
    expect(plan.scenes.single.r2vPrompt, 'product on table');
    expect(plan.totalSeconds, 5);
  });

  test('editing one component leaves others and their versions unchanged', () {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final notifier = container.read(
      creativePreviewControllerProvider.notifier,
    );
    notifier.loadPlan(mockCreativePlan);
    final before = container.read(creativePreviewControllerProvider);

    notifier.editComponent('concept', 'new concept');
    final after = container.read(creativePreviewControllerProvider);

    expect(after.plan.concept, 'new concept');
    expect(after.plan.audience, before.plan.audience);
    expect(after.plan.hook, before.plan.hook);
    expect(after.plan.scenes, before.plan.scenes);
    expect(after.componentVersions['concept'], 2);
    expect(after.componentVersions['audience'], 1);
    expect(after.revision, before.revision + 1);
  });

  test('undo restores previous plan and component version', () {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final notifier = container.read(
      creativePreviewControllerProvider.notifier,
    );
    notifier.loadPlan(mockCreativePlan);
    final original = container.read(creativePreviewControllerProvider).plan;

    notifier.editComponent('hook', 'new hook');
    expect(container.read(creativePreviewControllerProvider).canUndo, isTrue);

    notifier.undo();
    final state = container.read(creativePreviewControllerProvider);
    expect(state.plan.hook, original.hook);
    expect(state.componentVersions['hook'], 1);
    expect(state.canUndo, isFalse);
  });
}
