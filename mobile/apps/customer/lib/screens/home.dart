import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../widgets/product_card.dart';

class HomeScreen extends ConsumerWidget {
  const HomeScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final addresses = ref.watch(addressesProvider);
    return addresses.when(
      loading: () => const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (e, _) => Scaffold(body: ErrorView(message: errorMessage(e), onRetry: () => ref.invalidate(addressesProvider))),
      data: (list) => list.isEmpty ? const _SetLocation() : const _Storefront(),
    );
  }
}

/// First-run: a delivery address is mandatory before shopping.
class _SetLocation extends StatelessWidget {
  const _SetLocation();

  @override
  Widget build(BuildContext context) => Scaffold(
        backgroundColor: Colors.white,
        body: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              const Spacer(),
              const Icon(Icons.location_on_rounded, size: 72, color: BrandColors.green),
              const SizedBox(height: 16),
              const Text('Where should we deliver?', textAlign: TextAlign.center, style: TextStyle(fontSize: 24, fontWeight: FontWeight.w800)),
              const SizedBox(height: 8),
              const Text('Add your delivery address to see the nearest dark stores and delivery times.',
                  textAlign: TextAlign.center, style: TextStyle(color: BrandColors.inkSoft)),
              const Spacer(),
              FilledButton.icon(onPressed: () => context.push('/addresses/new?first=1'), icon: const Icon(Icons.my_location), label: const Text('Add delivery address')),
            ]),
          ),
        ),
      );
}

class _Storefront extends ConsumerWidget {
  const _Storefront();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final address = ref.watch(currentAddressProvider);
    final stores = ref.watch(nearbyStoresProvider);
    final store = ref.watch(currentStoreProvider);
    final categories = ref.watch(categoriesProvider);
    final popular = ref.watch(productsProvider(const ProductQuery(sort: 'popular', limit: 12)));
    final activeOrder = (ref.watch(ordersProvider).value ?? const []).where((o) => o.isActive && o.status != 'pending_payment').firstOrNull;

    return Scaffold(
      bottomNavigationBar: const CartBar(),
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(nearbyStoresProvider);
          ref.invalidate(categoriesProvider);
          ref.invalidate(ordersProvider);
        },
        child: CustomScrollView(slivers: [
          SliverAppBar(
            pinned: true,
            expandedHeight: 120,
            backgroundColor: BrandColors.yellow,
            foregroundColor: BrandColors.ink,
            title: InkWell(
              onTap: () => _pickAddress(context, ref),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(store == null ? 'Delivery' : 'Delivery in ${store.etaMinutes} minutes', style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w900)),
                Row(children: [
                  Flexible(child: Text(address?.short ?? '', overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 13))),
                  const Icon(Icons.arrow_drop_down),
                ]),
              ]),
            ),
            actions: [
              IconButton(onPressed: () => context.push('/orders'), icon: const Icon(Icons.receipt_long_outlined)),
              IconButton(onPressed: () => context.push('/profile'), icon: const Icon(Icons.account_circle_outlined)),
            ],
            bottom: PreferredSize(
              preferredSize: const Size.fromHeight(60),
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
                child: InkWell(
                  onTap: () => context.push('/search'),
                  child: Container(
                    height: 46,
                    padding: const EdgeInsets.symmetric(horizontal: 14),
                    decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(12), border: Border.all(color: BrandColors.line)),
                    child: const Row(children: [
                      Icon(Icons.search, color: BrandColors.inkSoft),
                      SizedBox(width: 10),
                      Text('Search "milk", "bread", "eggs"', style: TextStyle(color: BrandColors.inkFaint)),
                    ]),
                  ),
                ),
              ),
            ),
          ),
          if (activeOrder != null)
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 12, 12, 0),
                child: Card(
                  color: BrandColors.greenSoft,
                  child: ListTile(
                    leading: const Icon(Icons.delivery_dining, color: BrandColors.green, size: 32),
                    title: Text('Order #${activeOrder.number}', style: const TextStyle(fontWeight: FontWeight.w700)),
                    subtitle: Text(orderStatusLabels[activeOrder.status] ?? activeOrder.status),
                    trailing: const Text('Track', style: TextStyle(color: BrandColors.green, fontWeight: FontWeight.w800)),
                    onTap: () => context.push('/track/${activeOrder.id}'),
                  ),
                ),
              ),
            ),
          SliverToBoxAdapter(
            child: stores.when(
              loading: () => const Padding(padding: EdgeInsets.all(24), child: Center(child: CircularProgressIndicator())),
              error: (e, _) => ErrorView(message: errorMessage(e), onRetry: () => ref.invalidate(nearbyStoresProvider)),
              data: (list) => list.isEmpty
                  ? const EmptyState(icon: Icons.storefront_outlined, title: 'Not serviceable yet', subtitle: 'No dark store delivers to this address right now. Try another address.')
                  : _StorePicker(stores: list, selected: store),
            ),
          ),
          if (store != null) ...[
            const SliverToBoxAdapter(child: SectionTitle('Shop by category')),
            SliverToBoxAdapter(
              child: AsyncView(
                value: categories,
                builder: (cats) => GridView.count(
                  crossAxisCount: 4,
                  shrinkWrap: true,
                  physics: const NeverScrollableScrollPhysics(),
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  mainAxisSpacing: 10,
                  crossAxisSpacing: 10,
                  childAspectRatio: 0.72,
                  children: [for (final c in cats) _CategoryTile(category: c)],
                ),
              ),
            ),
            const SliverToBoxAdapter(child: SectionTitle('Popular near you')),
            SliverToBoxAdapter(child: AsyncView(value: popular, builder: (p) => ProductGrid(products: p, shrinkWrap: true))),
          ],
        ]),
      ),
    );
  }

  void _pickAddress(BuildContext context, WidgetRef ref) {
    final list = ref.read(addressesProvider).value ?? const [];
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      builder: (c) => SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Padding(padding: EdgeInsets.all(8), child: Text('Deliver to', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w800))),
          for (final a in list)
            ListTile(
              leading: const Icon(Icons.location_on_outlined),
              title: Text(a.label),
              subtitle: Text(a.short),
              onTap: () {
                ref.read(selectedAddressIdProvider.notifier).select(a.id);
                Navigator.pop(c);
              },
            ),
          ListTile(
            leading: const Icon(Icons.add, color: BrandColors.green),
            title: const Text('Add new address', style: TextStyle(color: BrandColors.green, fontWeight: FontWeight.w700)),
            onTap: () {
              Navigator.pop(c);
              context.push('/addresses/new');
            },
          ),
        ]),
      ),
    );
  }
}

/// Nearby dark stores sorted by fastest delivery.
class _StorePicker extends ConsumerWidget {
  const _StorePicker({required this.stores, required this.selected});

  final List<Store> stores;
  final Store? selected;

  @override
  Widget build(BuildContext context, WidgetRef ref) => SizedBox(
        height: 92,
        child: ListView.separated(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.fromLTRB(12, 12, 12, 0),
          itemCount: stores.length,
          separatorBuilder: (_, _) => const SizedBox(width: 10),
          itemBuilder: (_, i) {
            final s = stores[i];
            final active = s.id == selected?.id;
            return InkWell(
              onTap: () => ref.read(selectedStoreIdProvider.notifier).select(s.id),
              borderRadius: BorderRadius.circular(14),
              child: Container(
                width: 210,
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: Colors.white,
                  borderRadius: BorderRadius.circular(14),
                  border: Border.all(color: active ? BrandColors.green : BrandColors.line, width: active ? 2 : 1),
                ),
                child: Row(children: [
                  const Icon(Icons.storefront, color: BrandColors.green),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisAlignment: MainAxisAlignment.center, children: [
                      Text(s.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w700)),
                      Text('${s.etaMinutes} min · ${s.distanceKm.toStringAsFixed(1)} km', style: const TextStyle(color: BrandColors.inkSoft, fontSize: 12)),
                      if (i == 0) const Text('Fastest', style: TextStyle(color: BrandColors.green, fontSize: 11, fontWeight: FontWeight.w800)),
                    ]),
                  ),
                ]),
              ),
            );
          },
        ),
      );
}

class _CategoryTile extends StatelessWidget {
  const _CategoryTile({required this.category});

  final Category category;

  Color get _bg {
    final hex = category.color.replaceFirst('#', '');
    return Color(int.tryParse('FF$hex', radix: 16) ?? 0xFFE8F5E9);
  }

  @override
  Widget build(BuildContext context) => InkWell(
        onTap: () => context.push('/category/${category.id}?name=${Uri.encodeComponent(category.name)}'),
        borderRadius: BorderRadius.circular(14),
        child: Column(children: [
          AspectRatio(
            aspectRatio: 1,
            child: Container(
              decoration: BoxDecoration(color: _bg, borderRadius: BorderRadius.circular(14)),
              alignment: Alignment.center,
              child: category.iconUrl.isEmpty
                  ? Text(category.name.characters.first, style: const TextStyle(fontSize: 26, fontWeight: FontWeight.w900, color: BrandColors.green))
                  : NetImage(category.iconUrl, size: 48),
            ),
          ),
          const SizedBox(height: 6),
          Text(category.name, maxLines: 2, textAlign: TextAlign.center, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600, height: 1.15)),
        ]),
      );
}
