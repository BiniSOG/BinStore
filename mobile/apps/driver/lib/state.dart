import 'package:binstore_core/binstore_core.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// `{driver: {...}, kyc_required: bool}`
final driverProvider = FutureProvider<Map<String, dynamic>>((ref) async {
  ref.watch(sessionProvider);
  return ref.watch(apiProvider).get<Map<String, dynamic>>('/drivers/me');
});

final dashboardProvider = FutureProvider.autoDispose<Map<String, dynamic>>((ref) => ref.watch(apiProvider).get<Map<String, dynamic>>('/drivers/me/dashboard'));

final activeDeliveryProvider = FutureProvider.autoDispose<Delivery?>((ref) async {
  final r = await ref.watch(apiProvider).get<Map<String, dynamic>>('/drivers/me/deliveries/active');
  final d = r['delivery'];
  return d == null ? null : Delivery.fromJson(Map<String, dynamic>.from(d as Map));
});
