import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_client.dart';

class WalletSummary {
  const WalletSummary({required this.availableSatang, required this.reservedSatang});
  final int availableSatang;
  final int reservedSatang;

  factory WalletSummary.fromJson(Map<String, dynamic> json) => WalletSummary(
    availableSatang: (json['available'] as num?)?.toInt() ?? 0,
    reservedSatang: (json['reserved'] as num?)?.toInt() ?? 0,
  );
}

class WalletRepository {
  WalletRepository(this._api);
  final ApiClient _api;

  Future<WalletSummary> getWallet() async {
    return WalletSummary.fromJson(await _api.get('/v1/wallet'));
  }

  Future<List<Map<String, dynamic>>> getTransactions() async {
    final data = await _api.get('/v1/wallet/transactions');
    return (data['transactions'] as List<dynamic>? ?? const [])
        .whereType<Map<String, dynamic>>()
        .toList();
  }

  Future<WalletSummary> topup({
    required int amountSatang,
    required String idempotencyKey,
  }) async {
    final data = await _api.post(
      '/v1/wallet/topups',
      data: {'amountSatang': amountSatang, 'idempotencyKey': idempotencyKey},
    );
    return WalletSummary.fromJson(data);
  }
}

final walletRepositoryProvider = Provider<WalletRepository>(
  (ref) => WalletRepository(ref.watch(apiClientProvider)),
);
