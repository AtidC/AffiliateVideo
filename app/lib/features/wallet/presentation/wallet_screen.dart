import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_client.dart';
import '../../../core/theme/app_theme.dart';
import '../../../core/utils/money_formatter.dart';
import '../data/wallet_repository.dart';

class WalletScreen extends ConsumerStatefulWidget {
  const WalletScreen({super.key});

  @override
  ConsumerState<WalletScreen> createState() => _WalletScreenState();
}

class _WalletScreenState extends ConsumerState<WalletScreen> {
  int selectedAmount = 10000;
  final _customController = TextEditingController(text: '100');
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _customController.dispose();
    super.dispose();
  }

  Future<void> _topup() async {
    final amount = int.tryParse(_customController.text) ?? 0;
    if (amount < 100) {
      setState(() => _error = 'จำนวนเงินขั้นต่ำ ฿100');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(walletRepositoryProvider)
          .topup(
            amountSatang: amount * 100,
            idempotencyKey: 'topup-${DateTime.now().microsecondsSinceEpoch}',
          );
      ref.invalidate(walletSummaryProvider);
      ref.invalidate(walletTransactionsProvider);
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('เติมเงินสำเร็จ')),
        );
      }
    } on ApiException catch (e) {
      setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final wallet = ref.watch(walletSummaryProvider);
    final transactions = ref.watch(walletTransactionsProvider);

    return Scaffold(
      appBar: AppBar(title: const Text('กระเป๋าเงินของฉัน')),
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: () async {
            ref.invalidate(walletSummaryProvider);
            ref.invalidate(walletTransactionsProvider);
          },
          child: ListView(
            padding: const EdgeInsets.all(16),
            children: [
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: wallet.when(
                    loading: () => const Center(
                      child: Padding(
                        padding: EdgeInsets.all(12),
                        child: CircularProgressIndicator(),
                      ),
                    ),
                    error: (e, _) => Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text(
                          'ยอดเงินที่ใช้ได้',
                          style: TextStyle(color: AppColors.textMuted),
                        ),
                        const SizedBox(height: 4),
                        Text(
                          e is ApiException ? e.message : 'โหลดยอดเงินไม่สำเร็จ',
                          style: const TextStyle(color: AppColors.danger),
                        ),
                      ],
                    ),
                    data: (w) => Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text(
                          'ยอดเงินที่ใช้ได้',
                          style: TextStyle(color: AppColors.textMuted),
                        ),
                        const SizedBox(height: 4),
                        Text(
                          formatSatang(w.availableSatang),
                          style: const TextStyle(
                            fontSize: 28,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        if (w.reservedSatang > 0) ...[
                          const SizedBox(height: 4),
                          Text(
                            'ถูกจองไว้ ${formatSatang(w.reservedSatang)}',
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
              ),
              const SizedBox(height: 16),
              const Text(
                'เติมเงิน',
                style: TextStyle(fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                children: [
                  for (final amount in const [100, 200, 500, 1000])
                    ChoiceChip(
                      label: Text('฿$amount'),
                      selected: selectedAmount == amount * 100,
                      onSelected: (_) {
                        setState(() {
                          selectedAmount = amount * 100;
                          _customController.text = '$amount';
                        });
                      },
                    ),
                ],
              ),
              const SizedBox(height: 12),
              TextField(
                controller: _customController,
                keyboardType: TextInputType.number,
                decoration: const InputDecoration(
                  labelText: 'จำนวนเงิน (ขั้นต่ำ ฿100)',
                  prefixText: '฿ ',
                ),
              ),
              if (_error != null) ...[
                const SizedBox(height: 8),
                Text(_error!, style: const TextStyle(color: AppColors.danger)),
              ],
              const SizedBox(height: 12),
              FilledButton(
                onPressed: _busy ? null : _topup,
                child: _busy
                    ? const SizedBox(
                        height: 20,
                        width: 20,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Text('ดำเนินการเติมเงิน'),
              ),
              const SizedBox(height: 24),
              const Text(
                'รายการล่าสุด',
                style: TextStyle(fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 8),
              transactions.when(
                loading: () => const Center(child: CircularProgressIndicator()),
                error: (e, _) => Text(
                  e is ApiException ? e.message : 'โหลดรายการไม่สำเร็จ',
                  style: const TextStyle(color: AppColors.danger),
                ),
                data: (items) => items.isEmpty
                    ? const Text(
                        'ยังไม่มีรายการ',
                        style: TextStyle(color: AppColors.textMuted),
                      )
                    : Column(
                        children: [
                          for (final tx in items.reversed)
                            Card(
                              child: ListTile(
                                title: Text(tx['description'] as String? ?? ''),
                                subtitle: Text(tx['type'] as String? ?? ''),
                                trailing: Text(
                                  formatSatang(
                                    (tx['amount'] as num?)?.toInt() ?? 0,
                                  ),
                                ),
                              ),
                            ),
                        ],
                      ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

final walletSummaryProvider = FutureProvider<WalletSummary>((ref) async {
  return ref.watch(walletRepositoryProvider).getWallet();
});

final walletTransactionsProvider =
    FutureProvider<List<Map<String, dynamic>>>((ref) async {
      return ref.watch(walletRepositoryProvider).getTransactions();
    });
