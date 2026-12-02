import 'package:binstore_core/binstore_core.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// The merchant's store application; null when not registered yet.
final merchantProvider = FutureProvider<Merchant?>((ref) async {
  ref.watch(sessionProvider);
  try {
    return Merchant.fromJson(await ref.watch(apiProvider).get<Map<String, dynamic>>('/merchants/me'));
  } on ApiException catch (e) {
    if (e.status == 404) return null;
    rethrow;
  }
});

final activeOrdersProvider = FutureProvider.autoDispose<List<Order>>((ref) async {
  final r = await ref.watch(apiProvider).get<Map<String, dynamic>>('/merchant/orders', query: {'tab': 'active', 'limit': 50});
  return Paged.fromJson(r, Order.fromJson).items;
});

final pastOrdersProvider = FutureProvider.autoDispose<List<Order>>((ref) async {
  final r = await ref.watch(apiProvider).get<Map<String, dynamic>>('/merchant/orders', query: {'tab': 'past', 'limit': 50});
  return Paged.fromJson(r, Order.fromJson).items;
});

final dashboardProvider = FutureProvider.autoDispose<Map<String, dynamic>>((ref) => ref.watch(apiProvider).get<Map<String, dynamic>>('/merchant/dashboard'));

final categoriesProvider = FutureProvider<List<Category>>((ref) async {
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/categories');
  return list.map((e) => Category.fromJson(Map<String, dynamic>.from(e as Map))).toList();
});

/// Product list filter: '' (all), 'low', 'out'.
final productsProvider = FutureProvider.autoDispose.family<List<Product>, (String, String)>((ref, f) async {
  final r = await ref.watch(apiProvider).get<Map<String, dynamic>>('/merchant/products', query: {'stock': f.$1, 'q': f.$2, 'limit': 200});
  return Paged.fromJson(r, Product.fromJson).items;
});
