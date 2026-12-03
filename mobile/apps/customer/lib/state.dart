import 'package:binstore_core/binstore_core.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

// ---------------------------------------------------------------- addresses

final addressesProvider = FutureProvider<List<Address>>((ref) async {
  ref.watch(sessionProvider);
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/users/me/addresses');
  return list.map((e) => Address.fromJson(Map<String, dynamic>.from(e as Map))).toList();
});

/// The address the customer is shopping for (defaults to their default address).
class SelectedAddress extends Notifier<String?> {
  @override
  String? build() => null;

  void select(String id) => state = id;
}

final selectedAddressIdProvider = NotifierProvider<SelectedAddress, String?>(SelectedAddress.new);

final currentAddressProvider = Provider<Address?>((ref) {
  final list = ref.watch(addressesProvider).value ?? const [];
  if (list.isEmpty) return null;
  final id = ref.watch(selectedAddressIdProvider);
  return list.firstWhere((a) => a.id == id, orElse: () => list.firstWhere((a) => a.isDefault, orElse: () => list.first));
});

// ---------------------------------------------------------------- stores & catalog

/// Dark stores near the current address, fastest first.
final nearbyStoresProvider = FutureProvider<List<Store>>((ref) async {
  final addr = ref.watch(currentAddressProvider);
  if (addr == null) return const [];
  final r = await ref.watch(apiProvider).get<Map<String, dynamic>>('/stores/nearby', query: {'lat': addr.lat, 'lng': addr.lng});
  return (r['stores'] as List).map((e) => Store.fromJson(Map<String, dynamic>.from(e as Map))).toList();
});

class SelectedStore extends Notifier<String?> {
  @override
  String? build() => null;

  void select(String id) => state = id;
}

final selectedStoreIdProvider = NotifierProvider<SelectedStore, String?>(SelectedStore.new);

/// The store being browsed: the user's pick, else the one with the fastest ETA.
final currentStoreProvider = Provider<Store?>((ref) {
  final stores = ref.watch(nearbyStoresProvider).value ?? const [];
  if (stores.isEmpty) return null;
  final id = ref.watch(selectedStoreIdProvider);
  return stores.firstWhere((s) => s.id == id, orElse: () => stores.first);
});

final categoriesProvider = FutureProvider<List<Category>>((ref) async {
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/categories');
  return list.map((e) => Category.fromJson(Map<String, dynamic>.from(e as Map))).toList();
});

/// Product query parameters for listing screens.
class ProductQuery {
  const ProductQuery({this.categoryId, this.q, this.minPrice, this.maxPrice, this.inStock = false, this.fastOnly = false, this.sort = '', this.limit = 40});

  final String? categoryId;
  final String? q;
  final double? minPrice, maxPrice;
  final bool inStock;

  /// Search every nearby store that delivers within 15 minutes instead of the selected store.
  final bool fastOnly;
  final String sort;
  final int limit;

  @override
  bool operator ==(Object other) =>
      other is ProductQuery &&
      other.categoryId == categoryId &&
      other.q == q &&
      other.minPrice == minPrice &&
      other.maxPrice == maxPrice &&
      other.inStock == inStock &&
      other.fastOnly == fastOnly &&
      other.sort == sort &&
      other.limit == limit;

  @override
  int get hashCode => Object.hash(categoryId, q, minPrice, maxPrice, inStock, fastOnly, sort, limit);
}

final productsProvider = FutureProvider.autoDispose.family<List<Product>, ProductQuery>((ref, q) async {
  final store = ref.watch(currentStoreProvider);
  final addr = ref.watch(currentAddressProvider);
  if (store == null || addr == null) return const [];
  final r = await ref.watch(apiProvider).get<Map<String, dynamic>>('/products', query: {
    if (q.fastOnly) ...{'lat': addr.lat, 'lng': addr.lng, 'fast_delivery': true} else 'store_id': store.id,
    'category_id': ?q.categoryId,
    if (q.q != null && q.q!.isNotEmpty) 'q': q.q,
    'min_price': ?q.minPrice,
    'max_price': ?q.maxPrice,
    if (q.inStock) 'in_stock': true,
    if (q.sort.isNotEmpty) 'sort': q.sort,
    'limit': q.limit,
  });
  return Paged.fromJson(r, Product.fromJson).items;
});

final suggestionsProvider = FutureProvider.autoDispose.family<List<String>, String>((ref, term) async {
  if (term.trim().isEmpty) return const [];
  final store = ref.watch(currentStoreProvider);
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/products/suggest', query: {'q': term, 'store_id': ?store?.id});
  return list.cast<String>();
});

// ---------------------------------------------------------------- cart

class CartNotifier extends AsyncNotifier<Cart> {
  @override
  Future<Cart> build() async {
    ref.watch(sessionProvider);
    return Cart.fromJson(await ref.read(apiProvider).get<Map<String, dynamic>>('/cart'));
  }

  /// Sets an item's quantity (0 removes it). Throws [ApiException] with code
  /// `cart_store_conflict` when the cart holds another store's items.
  Future<void> setQuantity(String productId, int qty, {bool replaceCart = false}) async {
    final r = await ref.read(apiProvider).put<Map<String, dynamic>>('/cart/items', {'product_id': productId, 'quantity': qty, 'replace_cart': replaceCart});
    state = AsyncData(Cart.fromJson(r));
  }

  Future<void> clear() async {
    state = AsyncData(Cart.fromJson(await ref.read(apiProvider).delete<Map<String, dynamic>>('/cart')));
  }

  void reset() => state = AsyncData(Cart.empty);
}

final cartProvider = AsyncNotifierProvider<CartNotifier, Cart>(CartNotifier.new);

// ---------------------------------------------------------------- orders

final ordersProvider = FutureProvider<List<Order>>((ref) async {
  ref.watch(sessionProvider);
  final r = await ref.watch(apiProvider).get<Map<String, dynamic>>('/orders', query: {'limit': 50});
  return Paged.fromJson(r, Order.fromJson).items;
});

final orderProvider = FutureProvider.autoDispose.family<Order, String>((ref, id) async {
  return Order.fromJson(await ref.watch(apiProvider).get<Map<String, dynamic>>('/orders/$id'));
});

final notificationsProvider = FutureProvider<List<AppNotification>>((ref) async {
  ref.watch(sessionProvider);
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/notifications');
  return list.map((e) => AppNotification.fromJson(Map<String, dynamic>.from(e as Map))).toList();
});

/// Public coupons, shown as promo cards and in the offers list.
final couponsProvider = FutureProvider<List<Map<String, dynamic>>>((ref) async {
  ref.watch(sessionProvider);
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/coupons');
  return list.map((e) => Map<String, dynamic>.from(e as Map)).toList();
});

/// Home info banner dismissed for this session.
class BannerDismissed extends Notifier<bool> {
  @override
  bool build() => false;

  void dismiss() => state = true;
}

final bannerDismissedProvider = NotifierProvider<BannerDismissed, bool>(BannerDismissed.new);

/// Coupon code chosen from an offer card, prefilled in the cart.
class PendingCoupon extends Notifier<String?> {
  @override
  String? build() => null;

  void set(String? code) => state = code;
}

final pendingCouponProvider = NotifierProvider<PendingCoupon, String?>(PendingCoupon.new);
