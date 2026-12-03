import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../ui/style.dart';
import '../widgets/product_card.dart';

class HomeScreen extends ConsumerWidget {
  const HomeScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final addresses = ref.watch(addressesProvider);
    return addresses.when(
      loading: () => const LavScaffold(body: Center(child: CircularProgressIndicator())),
      error: (e, _) => LavScaffold(body: ErrorView(message: errorMessage(e), onRetry: () => ref.invalidate(addressesProvider))),
      data: (list) => list.isEmpty ? const _SetLocation() : const _Home(),
    );
  }
}

/// First run: a delivery address is mandatory before shopping.
class _SetLocation extends StatelessWidget {
  const _SetLocation();

  @override
  Widget build(BuildContext context) => LavScaffold(
        body: SafeArea(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              const Spacer(),
              Center(
                child: Container(
                  width: 120,
                  height: 120,
                  decoration: const BoxDecoration(shape: BoxShape.circle, color: Colors.white),
                  child: const Icon(Icons.location_on_rounded, size: 64, color: Lav.primary),
                ),
              ),
              const SizedBox(height: 24),
              const Text('Where should we deliver?', textAlign: TextAlign.center, style: TextStyle(fontSize: 26, fontWeight: FontWeight.w900, color: Lav.ink)),
              const SizedBox(height: 8),
              const Text('Add your address to see the nearest dark stores and delivery times.', textAlign: TextAlign.center, style: TextStyle(color: Lav.inkSoft)),
              const Spacer(),
              FilledButton.icon(onPressed: () => context.push('/addresses/new?first=1'), icon: const Icon(Icons.my_location), label: const Text('Add delivery address')),
            ]),
          ),
        ),
      );
}

class _Home extends ConsumerStatefulWidget {
  const _Home();

  @override
  ConsumerState<_Home> createState() => _HomeState();
}

class _HomeState extends ConsumerState<_Home> {
  bool _moreActions = false;

  Future<void> _refresh() async {
    ref.invalidate(nearbyStoresProvider);
    ref.invalidate(categoriesProvider);
    ref.invalidate(ordersProvider);
    ref.invalidate(couponsProvider);
    ref.invalidate(notificationsProvider);
  }

  @override
  Widget build(BuildContext context) {
    final address = ref.watch(currentAddressProvider);
    final stores = ref.watch(nearbyStoresProvider);
    final store = ref.watch(currentStoreProvider);
    final unread = (ref.watch(notificationsProvider).value ?? const []).where((n) => !n.read).length;
    final activeOrder = (ref.watch(ordersProvider).value ?? const []).where((o) => o.isActive && o.status != 'pending_payment').firstOrNull;
    final cart = ref.watch(cartProvider).value;

    return LavScaffold(
      bottomNavigationBar: const CartBar(),
      body: SafeArea(
        bottom: false,
        child: RefreshIndicator(
          onRefresh: _refresh,
          child: ListView(padding: const EdgeInsets.only(bottom: 24), children: [
            // ---------------------------------------------------------- header
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 12, 16, 16),
              child: Row(children: [
                Container(
                  width: 52,
                  height: 52,
                  decoration: BoxDecoration(
                    borderRadius: BorderRadius.circular(18),
                    gradient: const LinearGradient(colors: [Color(0xFFA855F7), Lav.primary], begin: Alignment.topLeft, end: Alignment.bottomRight),
                  ),
                  child: const Icon(Icons.electric_moped_rounded, color: Colors.white, size: 28),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: InkWell(
                    onTap: () => _pickAddress(context),
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(store == null ? 'Deliver to' : 'Delivery in ${store.etaMinutes} minutes', style: const TextStyle(color: Lav.inkSoft, fontWeight: FontWeight.w600)),
                      Row(children: [
                        Flexible(
                          child: Text(address?.short ?? '', maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w900, color: Lav.ink)),
                        ),
                        const Icon(Icons.keyboard_arrow_down_rounded, color: Lav.ink),
                      ]),
                    ]),
                  ),
                ),
                RoundIconButton(icon: Icons.notifications_none_rounded, badge: unread, tooltip: 'Notifications', onTap: () => context.push('/notifications')),
                const SizedBox(width: 10),
                RoundIconButton(icon: Icons.search_rounded, tooltip: 'Search', onTap: () => context.push('/search')),
              ]),
            ),

            // ---------------------------------------------------------- quick actions
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: Stack(clipBehavior: Clip.none, alignment: Alignment.bottomCenter, children: [
                SoftCard(
                  padding: const EdgeInsets.fromLTRB(8, 16, 8, 22),
                  child: Column(children: [
                    Row(children: [
                      Expanded(child: CircleTile(label: 'Shop', icon: Icons.storefront_rounded, index: 0, onTap: () => context.push('/categories'))),
                      Expanded(child: CircleTile(label: 'Stores', icon: Icons.location_city_rounded, index: 1, onTap: () => _pickStore(context))),
                      Expanded(child: CircleTile(label: 'Offers', icon: Icons.card_giftcard_rounded, index: 2, onTap: () => context.push('/offers'))),
                      Expanded(child: CircleTile(label: 'Reorder', icon: Icons.replay_rounded, index: 3, onTap: () => context.go('/orders'))),
                    ]),
                    AnimatedCrossFade(
                      duration: const Duration(milliseconds: 200),
                      crossFadeState: _moreActions ? CrossFadeState.showSecond : CrossFadeState.showFirst,
                      firstChild: const SizedBox(width: double.infinity),
                      secondChild: Padding(
                        padding: const EdgeInsets.only(top: 12),
                        child: Row(children: [
                          Expanded(child: CircleTile(label: 'Addresses', icon: Icons.home_work_outlined, index: 4, onTap: () => context.push('/addresses'))),
                          Expanded(child: CircleTile(label: 'Payments', icon: Icons.account_balance_wallet_outlined, index: 5, onTap: () => context.push('/payment-methods'))),
                          Expanded(child: CircleTile(label: 'Alerts', icon: Icons.notifications_active_outlined, index: 0, onTap: () => context.push('/notifications'))),
                          Expanded(child: CircleTile(label: 'Account', icon: Icons.person_outline_rounded, index: 1, onTap: () => context.go('/profile'))),
                        ]),
                      ),
                    ),
                  ]),
                ),
                Positioned(
                  bottom: -14,
                  child: Material(
                    color: Colors.white,
                    shape: const StadiumBorder(),
                    elevation: 3,
                    shadowColor: Lav.primary.withValues(alpha: 0.2),
                    child: InkWell(
                      customBorder: const StadiumBorder(),
                      onTap: () => setState(() => _moreActions = !_moreActions),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 4),
                        child: Icon(_moreActions ? Icons.keyboard_arrow_up_rounded : Icons.more_horiz_rounded, color: Lav.ink),
                      ),
                    ),
                  ),
                ),
              ]),
            ),

            // ---------------------------------------------------------- active order
            if (activeOrder != null) ...[
              const SizedBox(height: 28),
              InfoBanner(
                icon: Icons.delivery_dining_rounded,
                title: 'Order #${activeOrder.number}',
                body: '${orderStatusLabels[activeOrder.status] ?? activeOrder.status} · ${activeOrder.storeName}',
                onTap: () => context.push('/track/${activeOrder.id}'),
                trailing: const Padding(
                  padding: EdgeInsets.only(left: 8, top: 4),
                  child: Text('Track', style: TextStyle(color: Lav.primary, fontWeight: FontWeight.w800)),
                ),
              ),
            ],

            // ---------------------------------------------------------- stores
            stores.when(
              loading: () => const Padding(padding: EdgeInsets.all(32), child: Center(child: CircularProgressIndicator())),
              error: (e, _) => ErrorView(message: errorMessage(e), onRetry: () => ref.invalidate(nearbyStoresProvider)),
              data: (list) => list.isEmpty
                  ? const Padding(
                      padding: EdgeInsets.only(top: 24),
                      child: EmptyState(icon: Icons.storefront_outlined, title: 'Not serviceable yet', subtitle: 'No dark store delivers to this address right now. Try another address.'),
                    )
                  : const SizedBox.shrink(),
            ),
            if (store != null) ...[
              LavSection('Top Categories', onSeeAll: () => context.push('/categories')),
              const _CategoryGrid(limit: 10),
              if (!ref.watch(bannerDismissedProvider) && cart != null) ...[
                const SizedBox(height: 20),
                InfoBanner(
                  icon: Icons.local_offer_outlined,
                  title: 'Free delivery. Pay less.',
                  body: 'Orders above ${etb(cart.freeDeliveryThreshold == 0 ? 500 : cart.freeDeliveryThreshold)} ship free from ${store.name}.',
                  onClose: () => ref.read(bannerDismissedProvider.notifier).dismiss(),
                ),
              ],
              const SizedBox(height: 20),
              const _PromoRow(),
              LavSection('Stores near you', onSeeAll: () => _pickStore(context), action: 'Change'),
              _StoreRow(stores: stores.value ?? const [], selected: store),
              LavSection('Popular near you', onSeeAll: () => context.push('/search?q=')),
              Consumer(
                builder: (context, ref, _) => AsyncView(
                  value: ref.watch(productsProvider(const ProductQuery(sort: 'popular', limit: 12))),
                  builder: (p) => ProductGrid(products: p, shrinkWrap: true),
                ),
              ),
            ],
          ]),
        ),
      ),
    );
  }

  void _pickAddress(BuildContext context) {
    final list = ref.read(addressesProvider).value ?? const [];
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      backgroundColor: Colors.white,
      builder: (c) => SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Padding(padding: EdgeInsets.all(8), child: Text('Deliver to', style: TextStyle(fontSize: 20, fontWeight: FontWeight.w900))),
          for (final a in list)
            ListTile(
              leading: CircleAvatar(backgroundColor: Lav.primarySoft, child: Icon(a.label == 'Work' ? Icons.work_outline : Icons.home_outlined, color: Lav.primary)),
              title: Text(a.label, style: const TextStyle(fontWeight: FontWeight.w700)),
              subtitle: Text(a.short),
              onTap: () {
                ref.read(selectedAddressIdProvider.notifier).select(a.id);
                Navigator.pop(c);
              },
            ),
          ListTile(
            leading: const CircleAvatar(backgroundColor: Lav.primary, child: Icon(Icons.add, color: Colors.white)),
            title: const Text('Add new address', style: TextStyle(color: Lav.primary, fontWeight: FontWeight.w800)),
            onTap: () {
              Navigator.pop(c);
              context.push('/addresses/new');
            },
          ),
          const SizedBox(height: 8),
        ]),
      ),
    );
  }

  void _pickStore(BuildContext context) {
    final list = ref.read(nearbyStoresProvider).value ?? const [];
    final current = ref.read(currentStoreProvider);
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      backgroundColor: Colors.white,
      builder: (c) => SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const Padding(padding: EdgeInsets.all(8), child: Text('Stores near you', style: TextStyle(fontSize: 20, fontWeight: FontWeight.w900))),
          const Text('Sorted by fastest delivery', style: TextStyle(color: Lav.inkSoft)),
          for (final (i, s) in list.indexed)
            ListTile(
              leading: CircleAvatar(backgroundColor: Lav.pastels[i % 6], child: Icon(Icons.storefront_rounded, color: Lav.accents[i % 6])),
              title: Text(s.name, style: const TextStyle(fontWeight: FontWeight.w700)),
              subtitle: Text('${s.etaMinutes} min · ${s.distanceKm.toStringAsFixed(1)} km${i == 0 ? ' · Fastest' : ''}'),
              trailing: s.id == current?.id ? const Icon(Icons.check_circle, color: Lav.primary) : null,
              onTap: () {
                ref.read(selectedStoreIdProvider.notifier).select(s.id);
                Navigator.pop(c);
              },
            ),
          const SizedBox(height: 8),
        ]),
      ),
    );
  }
}

/// Round category icons, five per row (the "Top Brand" grid of the design).
class _CategoryGrid extends ConsumerWidget {
  const _CategoryGrid({this.limit});

  final int? limit;

  @override
  Widget build(BuildContext context, WidgetRef ref) => AsyncView(
        value: ref.watch(categoriesProvider),
        builder: (cats) => CategoryCircles(categories: limit == null ? cats : cats.take(limit!).toList()),
      );
}

class CategoryCircles extends StatelessWidget {
  const CategoryCircles({super.key, required this.categories, this.perRow = 5});

  final List<Category> categories;
  final int perRow;

  @override
  Widget build(BuildContext context) => GridView.builder(
        shrinkWrap: true,
        physics: const NeverScrollableScrollPhysics(),
        padding: const EdgeInsets.symmetric(horizontal: 12),
        gridDelegate: SliverGridDelegateWithFixedCrossAxisCount(crossAxisCount: perRow, mainAxisExtent: 106, crossAxisSpacing: 4, mainAxisSpacing: 6),
        itemCount: categories.length,
        itemBuilder: (_, i) {
          final c = categories[i];
          return CircleTile(
            label: shortCategoryName(c.name),
            icon: categoryIcon(c.slug),
            index: i,
            size: 60,
            bg: Colors.white,
            onTap: () => context.push('/category/${c.id}?name=${Uri.encodeComponent(c.name)}'),
          );
        },
      );
}

/// Offer cards built from the public coupons.
class _PromoRow extends ConsumerWidget {
  const _PromoRow();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final coupons = ref.watch(couponsProvider).value ?? const [];
    final cards = <Widget>[
      for (final (i, c) in coupons.indexed)
        PromoCard(
          kicker: c['discount_type'] == 'free_delivery' ? 'Free delivery' : 'Off',
          headline: switch (c['discount_type']) {
            'percent' => '${(c['discount_value'] as num).round()}%',
            'flat' => '${(c['discount_value'] as num).round()} ETB',
            _ => 'FREE',
          },
          caption: '${c['title']} · ${c['code']}',
          colors: promoGradients[i % promoGradients.length],
          icon: c['discount_type'] == 'free_delivery' ? Icons.local_shipping_rounded : Icons.percent_rounded,
          width: i == 0 ? 220 : 180,
          onTap: () {
            ref.read(pendingCouponProvider.notifier).set('${c['code']}');
            showMessage(context, 'Code ${c['code']} will be applied at checkout');
          },
        ),
      PromoCard(
        kicker: 'Fresh picks',
        headline: 'Hot deals',
        caption: 'Fruits & vegetables at their best price',
        colors: promoGradients[1],
        icon: Icons.local_fire_department_rounded,
        width: 180,
        onTap: () => context.push('/categories'),
      ),
    ];
    return SizedBox(
      height: 150,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 16),
        itemCount: cards.length,
        separatorBuilder: (_, _) => const SizedBox(width: 12),
        itemBuilder: (_, i) => cards[i],
      ),
    );
  }
}

class _StoreRow extends ConsumerWidget {
  const _StoreRow({required this.stores, required this.selected});

  final List<Store> stores;
  final Store? selected;

  @override
  Widget build(BuildContext context, WidgetRef ref) => SizedBox(
        height: 84,
        child: ListView.separated(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.symmetric(horizontal: 16),
          itemCount: stores.length,
          separatorBuilder: (_, _) => const SizedBox(width: 10),
          itemBuilder: (_, i) {
            final s = stores[i];
            final active = s.id == selected?.id;
            return Material(
              color: active ? Lav.primary : Colors.white,
              borderRadius: BorderRadius.circular(20),
              child: InkWell(
                borderRadius: BorderRadius.circular(20),
                onTap: () => ref.read(selectedStoreIdProvider.notifier).select(s.id),
                child: Container(
                  width: 210,
                  padding: const EdgeInsets.all(12),
                  child: Row(children: [
                    CircleAvatar(
                      backgroundColor: active ? Colors.white24 : Lav.primarySoft,
                      child: Icon(Icons.storefront_rounded, color: active ? Colors.white : Lav.primary),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisAlignment: MainAxisAlignment.center, children: [
                        Text(s.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: TextStyle(fontWeight: FontWeight.w800, color: active ? Colors.white : Lav.ink)),
                        Text('${s.etaMinutes} min · ${s.distanceKm.toStringAsFixed(1)} km${i == 0 ? ' · Fastest' : ''}',
                            style: TextStyle(fontSize: 12, color: active ? Colors.white70 : Lav.inkSoft)),
                      ]),
                    ),
                  ]),
                ),
              ),
            );
          },
        ),
      );
}
