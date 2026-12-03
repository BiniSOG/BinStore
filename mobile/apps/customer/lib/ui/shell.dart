import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import 'style.dart';

/// Bottom navigation: Home · Orders · Cart · More.
class AppShell extends ConsumerWidget {
  const AppShell({super.key, required this.shell});

  final StatefulNavigationShell shell;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final cartCount = ref.watch(cartProvider).value?.itemCount ?? 0;
    final activeOrders = (ref.watch(ordersProvider).value ?? const []).where((o) => o.isActive && o.status != 'pending_payment').length;
    return Scaffold(
      backgroundColor: Lav.bgBottom,
      body: shell,
      bottomNavigationBar: DecoratedBox(
        decoration: BoxDecoration(
          color: Colors.white,
          borderRadius: const BorderRadius.vertical(top: Radius.circular(26)),
          boxShadow: [BoxShadow(color: Lav.primary.withValues(alpha: 0.10), blurRadius: 24, offset: const Offset(0, -4))],
        ),
        child: ClipRRect(
          borderRadius: const BorderRadius.vertical(top: Radius.circular(26)),
          child: NavigationBar(
            selectedIndex: shell.currentIndex,
            onDestinationSelected: (i) => shell.goBranch(i, initialLocation: i == shell.currentIndex),
            destinations: [
              const NavigationDestination(icon: Icon(Icons.home_outlined), selectedIcon: Icon(Icons.home_rounded), label: 'Home'),
              NavigationDestination(
                icon: Badge(isLabelVisible: activeOrders > 0, label: Text('$activeOrders'), backgroundColor: Lav.primary, child: const Icon(Icons.receipt_long_outlined)),
                selectedIcon: const Icon(Icons.receipt_long_rounded),
                label: 'Orders',
              ),
              NavigationDestination(
                icon: Badge(isLabelVisible: cartCount > 0, label: Text('$cartCount'), backgroundColor: Lav.primary, child: const Icon(Icons.shopping_bag_outlined)),
                selectedIcon: Badge(isLabelVisible: cartCount > 0, label: Text('$cartCount'), backgroundColor: Lav.primary, child: const Icon(Icons.shopping_bag_rounded)),
                label: 'Cart',
              ),
              const NavigationDestination(icon: Icon(Icons.grid_view_outlined), selectedIcon: Icon(Icons.grid_view_rounded), label: 'More'),
            ],
          ),
        ),
      ),
    );
  }
}

/// Switches to a tab from anywhere inside the shell.
void goTab(BuildContext context, String path) => context.go(path);
