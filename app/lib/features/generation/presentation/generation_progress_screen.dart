import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/network/api_client.dart';
import '../../../core/theme/app_theme.dart';
import '../../../core/utils/money_formatter.dart';
import '../../creative_preview/presentation/creative_preview_controller.dart';
import '../data/generation_repository.dart';

class GenerationProgressScreen extends ConsumerStatefulWidget {
  const GenerationProgressScreen({super.key});

  @override
  ConsumerState<GenerationProgressScreen> createState() =>
      _GenerationProgressScreenState();
}

class _GenerationProgressScreenState
    extends ConsumerState<GenerationProgressScreen> {
  GenerationRunView? _run;
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _start());
  }

  Future<void> _start() async {
    final preview = ref.read(creativePreviewControllerProvider);
    final plan = preview.plan;
    if (plan.projectId.isEmpty) {
      setState(() => _error = 'ไม่พบโปรเจกต์ กรุณาสร้าง Creative Preview ใหม่');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final repo = ref.read(generationRepositoryProvider);
      var run = await repo.confirmAndGenerate(
        projectId: plan.projectId,
        planRevision: plan.revision,
        idempotencyKey: 'confirm-${plan.projectId}-${plan.revision}',
        aspectRatio: '9:16',
        resolution: '1080p',
        generateAudio: true,
        references: const [],
      );
      if (run.status == 'submitted' || run.status == 'processing') {
        run = await repo.pollRun(run.id);
      }
      if (mounted) setState(() => _run = run);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _retry(String sceneId) async {
    final run = _run;
    if (run == null) return;
    setState(() => _busy = true);
    try {
      final updated = await ref
          .read(generationRepositoryProvider)
          .retryScene(run.id, sceneId);
      if (mounted) setState(() => _run = updated);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final run = _run;
    return Scaffold(
      appBar: AppBar(title: const Text('กำลัง Generate')),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            const Text(
              'กำลังสร้างวิดีโอของคุณ',
              style: TextStyle(fontSize: 22, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 4),
            const Text(
              'แต่ละ Scene ทำงานแยกกัน หากมี Scene ล้มเหลว ระบบจะให้ลองใหม่เฉพาะ Scene นั้น',
              style: TextStyle(color: AppColors.textMuted),
            ),
            const SizedBox(height: 16),
            if (_busy && run == null)
              const Center(child: CircularProgressIndicator()),
            if (_error != null) ...[
              Text(_error!, style: const TextStyle(color: AppColors.danger)),
              const SizedBox(height: 12),
              OutlinedButton(
                onPressed: _busy ? null : _start,
                child: const Text('ลองอีกครั้ง'),
              ),
            ],
            if (run != null) ...[
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        mainAxisAlignment: MainAxisAlignment.spaceBetween,
                        children: [
                          const Text(
                            'R2V 1080p',
                            style: TextStyle(fontWeight: FontWeight.w700),
                          ),
                          Chip(label: Text(_statusLabel(run.status))),
                        ],
                      ),
                      const SizedBox(height: 12),
                      LinearProgressIndicator(
                        value: run.scenes.isEmpty
                            ? 0
                            : run.scenes
                                      .where((s) => s.status == 'succeeded')
                                      .length /
                                  run.scenes.length,
                      ),
                      const SizedBox(height: 8),
                      Text(
                        '${run.scenes.where((s) => s.status == 'succeeded').length} จาก ${run.scenes.length} Scenes',
                        style: const TextStyle(
                          fontSize: 12,
                          color: AppColors.textMuted,
                        ),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        'ประมาณการ ${formatSatang(run.estimateSatang)} · ใช้จริง ${formatSatang(run.actualSatang)}',
                        style: const TextStyle(
                          fontSize: 12,
                          color: AppColors.textMuted,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 12),
              for (final scene in run.scenes)
                Card(
                  child: ListTile(
                    title: Text(scene.sceneId),
                    subtitle: scene.errorMessage == null
                        ? null
                        : Text(
                            scene.errorMessage!,
                            style: const TextStyle(color: AppColors.danger),
                          ),
                    trailing: scene.status == 'failed'
                        ? TextButton(
                            onPressed: _busy ? null : () => _retry(scene.sceneId),
                            child: const Text('ลองใหม่'),
                          )
                        : Text(_statusLabel(scene.status)),
                  ),
                ),
            ],
          ],
        ),
      ),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: FilledButton(
            onPressed: run?.status == 'succeeded'
                ? () => context.push('/result')
                : null,
            child: const Text('ดูตัวอย่างผลลัพธ์'),
          ),
        ),
      ),
    );
  }

  String _statusLabel(String status) {
    switch (status) {
      case 'succeeded':
        return 'เสร็จแล้ว';
      case 'processing':
        return 'กำลังสร้าง';
      case 'failed':
        return 'ล้มเหลว';
      case 'submitted':
        return 'ส่งงานแล้ว';
      default:
        return 'รอคิว';
    }
  }
}
