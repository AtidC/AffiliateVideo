import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/theme/app_theme.dart';
import '../../../core/utils/money_formatter.dart';
import '../data/creative_repository.dart';
import 'creative_preview_controller.dart';

class CreativePreviewScreen extends ConsumerWidget {
  const CreativePreviewScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(creativePreviewControllerProvider);
    final controller = ref.read(creativePreviewControllerProvider.notifier);
    final plan = state.plan;

    return Scaffold(
      appBar: AppBar(
        title: const Text('Creative Preview'),
        leading: IconButton(
          icon: const Icon(Icons.arrow_back),
          onPressed: () => context.pop(),
        ),
      ),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 140),
          children: [
            Row(
              children: [
                const CircleAvatar(child: Icon(Icons.spa_outlined)),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'REVISION ${state.revision.toString().padLeft(2, '0')}',
                        style: const TextStyle(
                          fontSize: 11,
                          color: AppColors.textMuted,
                        ),
                      ),
                      Text(
                        plan.productTitle,
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ],
                  ),
                ),
                if (state.canUndo)
                  IconButton(
                    key: const Key('undoButton'),
                    tooltip: 'ย้อนกลับ',
                    icon: const Icon(Icons.undo),
                    onPressed: controller.undo,
                  ),
                const Chip(label: Text('ร่าง')),
              ],
            ),
            const SizedBox(height: 16),
            const Text(
              'นี่คือไอเดียที่ AI คิดให้คุณ',
              style: TextStyle(fontSize: 22, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 4),
            const Text(
              'ตรวจดูภาพรวมก่อน หากไม่ชอบส่วนไหน กดแก้เฉพาะส่วนนั้นได้เลย',
              style: TextStyle(color: AppColors.textMuted),
            ),
            const SizedBox(height: 16),
            _EditableCard(
              title: 'Creative Concept',
              body: plan.concept,
              onEdit: () => _openEditor(
                context,
                controller,
                'concept',
                'Creative Concept',
                plan.concept,
              ),
            ),
            _EditableCard(
              title: 'กลุ่มเป้าหมาย',
              body: plan.audience,
              onEdit: () => _openEditor(
                context,
                controller,
                'audience',
                'กลุ่มเป้าหมาย',
                plan.audience,
              ),
            ),
            _EditableCard(
              title: 'ตัวละครหลัก',
              body: plan.character,
              onEdit: () => _openEditor(
                context,
                controller,
                'character',
                'ตัวละครหลัก',
                plan.character,
              ),
            ),
            _EditableCard(
              title: 'Visual Direction',
              body: plan.visualDirection,
              onEdit: () => _openEditor(
                context,
                controller,
                'visual',
                'Visual Direction',
                plan.visualDirection,
              ),
            ),
            _EditableCard(
              title: 'Hook & Script',
              body: '${plan.hook}\n${plan.script}',
              onEdit: () => _openEditor(
                context,
                controller,
                'script',
                'Hook & Script',
                plan.script,
              ),
            ),
            _EditableCard(
              title: 'Audio Direction',
              body: plan.audio,
              onEdit: () => _openEditor(
                context,
                controller,
                'audio',
                'Audio Direction',
                plan.audio,
              ),
            ),
            const SizedBox(height: 8),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(
                  'Storyboard · ${plan.scenes.length} Scenes',
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
                Text(
                  'รวม ${plan.totalSeconds} วินาที',
                  style: const TextStyle(
                    fontSize: 12,
                    color: AppColors.textMuted,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            for (final scene in plan.scenes)
              Card(
                margin: const EdgeInsets.only(bottom: 12),
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Chip(
                            label: Text(
                              '${scene.id.toUpperCase()} · ${scene.purpose}',
                            ),
                          ),
                          const Spacer(),
                          Text(
                            '${scene.durationSeconds} sec',
                            style: const TextStyle(
                              fontSize: 12,
                              color: AppColors.textMuted,
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 6),
                      Text(scene.visualAction),
                      const SizedBox(height: 6),
                      Text(
                        'Camera: ${scene.camera}',
                        style: const TextStyle(
                          fontSize: 12,
                          color: AppColors.textMuted,
                        ),
                      ),
                      Text(
                        'Voice: ${scene.voiceover}',
                        style: const TextStyle(
                          fontSize: 12,
                          color: AppColors.textMuted,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            Card(
              color: const Color(0xFFF1F5EC),
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Text(
                      'ทำไม AI ถึงเลือกไอเดียนี้?',
                      style: TextStyle(fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 6),
                    Text(plan.rationale, style: const TextStyle(fontSize: 13)),
                  ],
                ),
              ),
            ),
            if (plan.facts.isNotEmpty || plan.unknowns.isNotEmpty) ...[
              const SizedBox(height: 12),
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text(
                        'ข้อมูลสินค้าที่ตรวจสอบได้',
                        style: TextStyle(fontWeight: FontWeight.w700),
                      ),
                      const SizedBox(height: 6),
                      for (final fact in plan.facts)
                        Text('• $fact', style: const TextStyle(fontSize: 13)),
                      if (plan.unknowns.isNotEmpty) ...[
                        const SizedBox(height: 8),
                        Text(
                          'ยังไม่ทราบ: ${plan.unknowns.join(', ')}',
                          style: const TextStyle(
                            fontSize: 12,
                            color: AppColors.textMuted,
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            ],
            const SizedBox(height: 16),
            const Text(
              'Planned Reference Inputs',
              style: TextStyle(fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 4),
            const Text(
              'ภาพสินค้าที่ดึงจากหน้าเว็บ (ถ้ามี) และรูป Character ที่คุณอัปโหลด (ถ้ามี) — v1 ไม่มีการสร้างภาพ',
              style: TextStyle(fontSize: 12, color: AppColors.textMuted),
            ),
            const SizedBox(height: 16),
            Card(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  children: [
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        const Text(
                          'ประมาณการค่าใช้จ่าย',
                          style: TextStyle(fontWeight: FontWeight.w700),
                        ),
                        Text(
                          formatSatang(plan.estimatedCostSatang),
                          style: const TextStyle(fontWeight: FontWeight.w700),
                        ),
                      ],
                    ),
                    const Divider(height: 24),
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        const Text('Wallet balance'),
                        Text(formatSatang(state.walletSatang)),
                      ],
                    ),
                    const SizedBox(height: 6),
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        const Text('คงเหลือหลังทำรายการ (ประมาณ)'),
                        Text(formatSatang(state.remainingSatang)),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
      bottomNavigationBar: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: FilledButton(
            key: const Key('confirmGenerateButton'),
            onPressed: state.canAfford
                ? () async {
                    if (plan.projectId.isNotEmpty) {
                      try {
                        await ref
                            .read(creativeRepositoryProvider)
                            .approve(plan.projectId);
                      } catch (_) {
                        // Approval is retried by the backend flow; keep going.
                      }
                    }
                    if (context.mounted) context.push('/progress');
                  }
                : null,
            child: const Text('ยืนยันและเริ่ม Generate'),
          ),
        ),
      ),
    );
  }

  Future<void> _openEditor(
    BuildContext context,
    CreativePreviewController controller,
    String key,
    String title,
    String initial,
  ) async {
    final textController = TextEditingController(text: initial);
    final result = await showModalBottomSheet<String>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => Padding(
        padding: EdgeInsets.fromLTRB(
          16,
          16,
          16,
          MediaQuery.of(ctx).viewInsets.bottom + 16,
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'แก้ไข: $title',
              style: const TextStyle(fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 12),
            TextField(controller: textController, maxLines: 4),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(
                  child: OutlinedButton(
                    onPressed: () => Navigator.pop(ctx),
                    child: const Text('ยกเลิก'),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: FilledButton(
                    onPressed: () => Navigator.pop(ctx, textController.text),
                    child: const Text('บันทึกเวอร์ชันใหม่'),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
    if (result != null && result.trim().isNotEmpty) {
      controller.editComponent(key, result.trim());
    }
  }
}

class _EditableCard extends StatelessWidget {
  const _EditableCard({
    required this.title,
    required this.body,
    required this.onEdit,
  });
  final String title;
  final String body;
  final VoidCallback onEdit;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.only(bottom: 12),
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    title,
                    style: const TextStyle(fontWeight: FontWeight.w700),
                  ),
                ),
                TextButton(onPressed: onEdit, child: const Text('แก้ไข')),
              ],
            ),
            Text(body),
          ],
        ),
      ),
    );
  }
}
