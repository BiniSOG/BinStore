import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../ui/style.dart';
import '../widgets/product_card.dart';

const paymentMethods = {
  'telebirr': ('TeleBirr', Icons.phone_android),
  'chapa': ('Chapa', Icons.credit_card),
  'arifpay': ('ArifPay', Icons.account_balance_wallet_outlined),
};

final _couponsProvider = FutureProvider.autoDispose<List<Map<String, dynamic>>>((ref) async {
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/coupons');
  return list.map((e) => Map<String, dynamic>.from(e as Map)).toList();
});

class CartScreen extends ConsumerStatefulWidget {
  const CartScreen({super.key});

  @override
  ConsumerState<CartScreen> createState() => _CartScreenState();
}

class _CartScreenState extends ConsumerState<CartScreen> {
  final _coupon = TextEditingController();
  final _notes = TextEditingController();
  Map<String, dynamic>? _applied; // {code, discount, free_delivery, delivery_fee, total}
  String? _couponError;
  double _tip = 0;
  String _method = 'telebirr';
  bool _placing = false;
  bool _applying = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _usePendingCoupon());
  }

  /// Applies a code the customer picked from an offer card.
  void _usePendingCoupon() {
    final code = ref.read(pendingCouponProvider);
    if (code == null || !mounted) return;
    ref.read(pendingCouponProvider.notifier).set(null);
    if ((ref.read(cartProvider).value?.items ?? const []).isNotEmpty) _applyCoupon(code);
  }

  @override
  void dispose() {
    _coupon.dispose();
    _notes.dispose();
    super.dispose();
  }

  Future<void> _applyCoupon([String? code]) async {
    final c = (code ?? _coupon.text).trim();
    if (c.isEmpty) return;
    _coupon.text = c;
    setState(() {
      _applying = true;
      _couponError = null;
    });
    try {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/cart/coupon', {'code': c});
      setState(() => _applied = r);
    } catch (e) {
      setState(() {
        _applied = null;
        _couponError = errorMessage(e); // invalid promo → error shown
      });
    } finally {
      if (mounted) setState(() => _applying = false);
    }
  }

  Future<void> _placeOrder(Cart cart, Address address) async {
    setState(() => _placing = true);
    try {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/orders/checkout', {
        'address': {...address.toJson(), 'contact_name': ref.read(sessionProvider)?.user.name},
        'payment_method': _method,
        'coupon_code': _applied?['code'] ?? '',
        'tip': _tip,
        'notes': _notes.text.trim(),
      });
      final order = r['order'] as Map;
      final payment = r['payment'] as Map?;
      ref.read(cartProvider.notifier).reset();
      ref.invalidate(ordersProvider);
      if (mounted) context.push('/pay/${order['id']}', extra: payment?['checkout_url'] as String?);
    } catch (e) {
      if (mounted) showMessage(context, errorMessage(e), error: true);
      ref.invalidate(cartProvider);
    } finally {
      if (mounted) setState(() => _placing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final cart = ref.watch(cartProvider);
    final address = ref.watch(currentAddressProvider);
    ref.listen(pendingCouponProvider, (_, code) {
      if (code != null) _usePendingCoupon();
    });
    return LavScaffold(
      appBar: AppBar(title: const Text('My cart')),
      body: AsyncView(
        value: cart,
        onRetry: () => ref.invalidate(cartProvider),
        builder: (c) {
          if (c.items.isEmpty) {
            return EmptyState(
              icon: Icons.shopping_bag_outlined,
              title: 'Your cart is empty',
              subtitle: 'Add items to start an order.',
              action: OutlinedButton(onPressed: () => context.go('/'), child: const Text('Browse products')),
            );
          }
          // Re-validate coupon when the cart total changes.
          final discount = (_applied?['discount'] as num?)?.toDouble() ?? 0;
          final freeDelivery = _applied?['free_delivery'] == true;
          final fee = freeDelivery ? 0.0 : c.deliveryFee;
          final total = c.subtotal - discount + fee + _tip;
          return ListView(padding: const EdgeInsets.only(bottom: 140), children: [
            if (c.storeName.isNotEmpty)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 16, 16, 0),
                child: Row(children: [
                  const Icon(Icons.storefront, color: Lav.primary, size: 20),
                  const SizedBox(width: 8),
                  Text('From ${c.storeName}', style: const TextStyle(fontWeight: FontWeight.w700)),
                ]),
              ),
            Card(
              margin: const EdgeInsets.all(12),
              child: Column(children: [
                for (final i in c.items) _CartLine(item: i, storeId: c.storeId ?? ''),
              ]),
            ),
            if (c.hasUnavailable)
              const Padding(
                padding: EdgeInsets.symmetric(horizontal: 16),
                child: Text('Some items are out of stock. Remove them to continue.', style: TextStyle(color: BrandColors.danger, fontWeight: FontWeight.w600)),
              ),
            if (c.deliveryFee > 0)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: Text('Add ${etb(c.freeDeliveryThreshold - c.subtotal)} more for free delivery', style: const TextStyle(color: Lav.primary, fontWeight: FontWeight.w600)),
              ),
            const SectionTitle('Offers'),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: Row(children: [
                Expanded(
                  child: TextField(
                    controller: _coupon,
                    textCapitalization: TextCapitalization.characters,
                    decoration: InputDecoration(hintText: 'Enter promo code', prefixIcon: const Icon(Icons.local_offer_outlined), errorText: _couponError),
                  ),
                ),
                const SizedBox(width: 8),
                _applied == null
                    ? OutlinedButton(onPressed: _applying ? null : _applyCoupon, child: const Text('Apply'))
                    : TextButton(onPressed: () => setState(() => _applied = null), child: const Text('Remove')),
              ]),
            ),
            if (_applied != null)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                child: Text(
                  freeDelivery ? '✓ ${_applied!['code']} applied — free delivery' : '✓ ${_applied!['code']} applied — you save ${etb(discount)}',
                  style: const TextStyle(color: Lav.primary, fontWeight: FontWeight.w700),
                ),
              ),
            Consumer(builder: (context, ref, _) {
              final coupons = ref.watch(_couponsProvider).value ?? const [];
              if (coupons.isEmpty) return const SizedBox.shrink();
              return SizedBox(
                height: 48,
                child: ListView(scrollDirection: Axis.horizontal, padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6), children: [
                  for (final cp in coupons)
                    Padding(
                      padding: const EdgeInsets.only(right: 8),
                      child: ActionChip(label: Text('${cp['code']} · ${cp['title']}'), onPressed: () => _applyCoupon('${cp['code']}')),
                    ),
                ]),
              );
            }),
            const SectionTitle('Tip your delivery partner'),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(children: [
                  for (final t in [0, 10, 20, 30, 50])
                    Padding(
                      padding: const EdgeInsets.only(right: 8),
                      child: ChoiceChip(label: Text(t == 0 ? 'No tip' : '$t ETB'), selected: _tip == t, onSelected: (_) => setState(() => _tip = t.toDouble())),
                    ),
                ]),
              ),
            ),
            const SectionTitle('Deliver to'),
            Card(
              margin: const EdgeInsets.symmetric(horizontal: 12),
              child: ListTile(
                leading: const Icon(Icons.location_on, color: Lav.primary),
                title: Text(address?.label ?? 'Add an address'),
                subtitle: Text(address?.short ?? ''),
                trailing: TextButton(onPressed: () => context.push('/addresses'), child: const Text('Change')),
              ),
            ),
            Padding(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 0),
              child: TextField(controller: _notes, decoration: const InputDecoration(hintText: 'Delivery instructions (optional)', prefixIcon: Icon(Icons.edit_note))),
            ),
            const SectionTitle('Pay with'),
            Card(
              margin: const EdgeInsets.symmetric(horizontal: 12),
              child: RadioGroup<String>(
                groupValue: _method,
                onChanged: (v) => setState(() => _method = v!),
                child: Column(children: [
                  for (final e in paymentMethods.entries)
                    RadioListTile<String>(value: e.key, title: Text(e.value.$1), secondary: Icon(e.value.$2)),
                ]),
              ),
            ),
            const SectionTitle('Bill details'),
            Card(
              margin: const EdgeInsets.symmetric(horizontal: 12),
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(children: [
                  KeyValueRow('Items total', etb(c.subtotal)),
                  if (c.savings > 0) KeyValueRow('You save on MRP', etb(c.savings), color: Lav.primary),
                  if (discount > 0) KeyValueRow('Promo discount', '− ${etb(discount)}', color: Lav.primary),
                  KeyValueRow('Delivery fee', fee == 0 ? 'FREE' : etb(fee)),
                  if (_tip > 0) KeyValueRow('Tip', etb(_tip)),
                  const Divider(),
                  KeyValueRow('To pay', etb(total), bold: true),
                ]),
              ),
            ),
          ]);
        },
      ),
      bottomSheet: cart.value == null || cart.value!.items.isEmpty
          ? null
          : SafeArea(
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: FilledButton(
                  onPressed: _placing || address == null || cart.value!.hasUnavailable ? null : () => _placeOrder(cart.value!, address),
                  child: _placing
                      ? const SizedBox(width: 22, height: 22, child: CircularProgressIndicator(strokeWidth: 2.5, color: Colors.white))
                      : Text('Pay with ${paymentMethods[_method]!.$1}'),
                ),
              ),
            ),
    );
  }
}

class _CartLine extends StatelessWidget {
  const _CartLine({required this.item, required this.storeId});

  final CartItem item;
  final String storeId;

  @override
  Widget build(BuildContext context) {
    final asProduct = Product(
      id: item.productId,
      storeId: storeId,
      categoryId: null,
      categoryName: '',
      sku: '',
      name: item.name,
      description: '',
      price: item.price,
      mrp: item.mrp,
      unit: item.unit,
      imageUrl: item.imageUrl,
      stock: item.available ? item.stock : 0,
      lowStockThreshold: 5,
      shelfLocation: '',
      isActive: true,
    );
    return Padding(
      padding: const EdgeInsets.all(12),
      child: Row(children: [
        Opacity(opacity: item.available ? 1 : 0.4, child: ProductThumb(url: item.imageUrl, size: 60)),
        const SizedBox(width: 12),
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(item.name, style: const TextStyle(fontWeight: FontWeight.w600)),
            Text(item.unit, style: const TextStyle(color: Lav.inkFaint, fontSize: 12)),
            Text(etb(item.price), style: const TextStyle(fontWeight: FontWeight.w700)),
          ]),
        ),
        item.available
            ? QuantityStepper(product: asProduct)
            : Consumer(
                builder: (context, ref, _) => TextButton(
                  onPressed: () => changeQuantity(context, ref, asProduct, 0),
                  child: const Text('Remove', style: TextStyle(color: BrandColors.danger)),
                ),
              ),
      ]),
    );
  }
}
