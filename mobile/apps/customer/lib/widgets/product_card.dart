import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../ui/style.dart';

/// Adds/removes a product, handling the "cart has another store" conflict.
Future<void> changeQuantity(BuildContext context, WidgetRef ref, Product p, int qty) async {
  final cart = ref.read(cartProvider.notifier);
  try {
    await cart.setQuantity(p.id, qty);
  } on ApiException catch (e) {
    if (e.code != 'cart_store_conflict' || !context.mounted) {
      if (context.mounted) showMessage(context, e.display, error: true);
      return;
    }
    final replace = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: const Text('Replace cart items?'),
        content: const Text('Your cart contains items from another store. Do you want to clear it and add this item?'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('No')),
          FilledButton(onPressed: () => Navigator.pop(c, true), child: const Text('Replace')),
        ],
      ),
    );
    if (replace == true && context.mounted) {
      await guard(context, () => cart.setQuantity(p.id, qty, replaceCart: true));
    }
  }
}

class QuantityStepper extends ConsumerStatefulWidget {
  const QuantityStepper({super.key, required this.product, this.compact = false});

  final Product product;
  final bool compact;

  @override
  ConsumerState<QuantityStepper> createState() => _QuantityStepperState();
}

class _QuantityStepperState extends ConsumerState<QuantityStepper> {
  bool _busy = false;

  Future<void> _set(int q) async {
    setState(() => _busy = true);
    await changeQuantity(context, ref, widget.product, q);
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final p = widget.product;
    final qty = ref.watch(cartProvider).value?.quantityOf(p.id) ?? 0;
    if (!p.inStock) {
      return Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(color: Colors.grey.shade200, borderRadius: BorderRadius.circular(10)),
        child: const Text('Out of Stock', style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: Lav.inkSoft)),
      );
    }
    if (qty == 0) {
      return OutlinedButton(
        onPressed: _busy ? null : () => _set(1),
        style: OutlinedButton.styleFrom(
          foregroundColor: Lav.primary,
          side: const BorderSide(color: Lav.primary, width: 1.5),
          minimumSize: const Size(72, 36),
          padding: const EdgeInsets.symmetric(horizontal: 12),
        ),
        child: _busy ? const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2)) : const Text('ADD', style: TextStyle(fontWeight: FontWeight.w800)),
      );
    }
    return Container(
      height: 36,
      decoration: BoxDecoration(color: Lav.primary, borderRadius: BorderRadius.circular(12)),
      child: Row(mainAxisSize: MainAxisSize.min, children: [
        _btn(Icons.remove, _busy ? null : () => _set(qty - 1)),
        SizedBox(
          width: 26,
          child: Center(
            child: _busy
                ? const SizedBox(width: 14, height: 14, child: CircularProgressIndicator(strokeWidth: 2, color: Colors.white))
                : Text('$qty', style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w800)),
          ),
        ),
        _btn(Icons.add, _busy || qty >= p.stock ? null : () => _set(qty + 1)),
      ]),
    );
  }

  Widget _btn(IconData icon, VoidCallback? onTap) => InkWell(
        onTap: onTap,
        child: Padding(padding: const EdgeInsets.symmetric(horizontal: 8), child: Icon(icon, size: 18, color: onTap == null ? Colors.white54 : Colors.white)),
      );
}

/// Grid tile used in category, search and home screens.
class ProductTile extends StatelessWidget {
  const ProductTile({super.key, required this.product});

  final Product product;

  @override
  Widget build(BuildContext context) {
    final p = product;
    return Container(
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(22),
        boxShadow: [BoxShadow(color: Lav.primary.withValues(alpha: 0.07), blurRadius: 16, offset: const Offset(0, 6))],
      ),
      child: Padding(
        padding: const EdgeInsets.all(10),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Stack(children: [
            Opacity(opacity: p.inStock ? 1 : 0.45, child: AspectRatio(aspectRatio: 1, child: LayoutBuilder(builder: (_, c) => ProductThumb(url: p.imageUrl, size: c.maxWidth)))),
            if (p.discountPct > 0)
              Positioned(
                left: 0,
                top: 0,
                child: Container(
                  padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
                  decoration: BoxDecoration(color: Lav.primary, borderRadius: BorderRadius.circular(8)),
                  child: Text('${p.discountPct}% OFF', style: const TextStyle(color: Colors.white, fontSize: 10, fontWeight: FontWeight.w800)),
                ),
              ),
            if (!p.inStock)
              Positioned.fill(
                child: Center(
                  child: Container(
                    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
                    decoration: BoxDecoration(color: BrandColors.ink.withValues(alpha: 0.8), borderRadius: BorderRadius.circular(6)),
                    child: const Text('Out of Stock', style: TextStyle(color: Colors.white, fontSize: 11, fontWeight: FontWeight.w700)),
                  ),
                ),
              ),
          ]),
          const SizedBox(height: 8),
          Text(p.name, maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w600, height: 1.2)),
          Text(p.unit, style: const TextStyle(color: Lav.inkFaint, fontSize: 12)),
          const Spacer(),
          Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(etb(p.price), style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 13)),
                if (p.mrp > p.price)
                  Text(etb(p.mrp), style: const TextStyle(decoration: TextDecoration.lineThrough, color: Lav.inkFaint, fontSize: 11)),
              ]),
            ),
            QuantityStepper(product: p),
          ]),
        ]),
      ),
    );
  }
}

class ProductGrid extends StatelessWidget {
  const ProductGrid({super.key, required this.products, this.shrinkWrap = false});

  final List<Product> products;
  final bool shrinkWrap;

  @override
  Widget build(BuildContext context) => GridView.builder(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 100),
        shrinkWrap: shrinkWrap,
        physics: shrinkWrap ? const NeverScrollableScrollPhysics() : null,
        gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(maxCrossAxisExtent: 200, mainAxisExtent: 290, crossAxisSpacing: 12, mainAxisSpacing: 12),
        itemCount: products.length,
        itemBuilder: (_, i) => ProductTile(product: products[i]),
      );
}

/// Floating "View cart" bar that updates instantly with item count and total.
class CartBar extends ConsumerWidget {
  const CartBar({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final cart = ref.watch(cartProvider).value;
    if (cart == null || cart.itemCount == 0) return const SizedBox.shrink();
    return SafeArea(
      minimum: const EdgeInsets.fromLTRB(12, 0, 12, 12),
      child: Material(
        color: Lav.primaryDark,
        borderRadius: BorderRadius.circular(20),
        elevation: 8,
        shadowColor: Lav.primary.withValues(alpha: 0.4),
        child: InkWell(
          borderRadius: BorderRadius.circular(20),
          onTap: () => context.go('/cart'),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
            child: Row(children: [
              Badge(
                label: Text('${cart.itemCount}'),
                backgroundColor: Colors.white,
                textColor: Lav.primaryDark,
                child: const Icon(Icons.shopping_bag_outlined, color: Colors.white),
              ),
              const SizedBox(width: 14),
              Expanded(
                child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text('${cart.itemCount} item${cart.itemCount == 1 ? '' : 's'}', style: const TextStyle(color: Colors.white70, fontSize: 12)),
                  Text(etb(cart.subtotal), style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w800, fontSize: 16)),
                ]),
              ),
              const Text('View cart', style: TextStyle(color: Colors.white, fontWeight: FontWeight.w800)),
              const Icon(Icons.chevron_right, color: Colors.white),
            ]),
          ),
        ),
      ),
    );
  }
}

/// Product photo on a soft lavender tile (placeholder icon when missing).
class ProductThumb extends StatelessWidget {
  const ProductThumb({super.key, required this.url, this.size = 56, this.radius = 16});

  final String url;
  final double size;
  final double radius;

  @override
  Widget build(BuildContext context) {
    final placeholder = Icon(Icons.shopping_basket_outlined, size: size * 0.4, color: const Color(0xFFB9A3E8));
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(color: const Color(0xFFF4EEFF), borderRadius: BorderRadius.circular(radius)),
      clipBehavior: Clip.antiAlias,
      child: url.isEmpty
          ? placeholder
          : Image.network(url, width: size, height: size, fit: BoxFit.cover, errorBuilder: (_, _, _) => placeholder, loadingBuilder: (_, child, p) => p == null ? child : Center(child: placeholder)),
    );
  }
}
