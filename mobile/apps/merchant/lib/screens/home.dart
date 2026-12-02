import 'package:audioplayers/audioplayers.dart';
import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../state.dart';
import 'account.dart';
import 'orders.dart';
import 'products.dart';
import 'reports.dart';

class HomeShell extends ConsumerStatefulWidget {
  const HomeShell({super.key});

  @override
  ConsumerState<HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends ConsumerState<HomeShell> {
  int _tab = 0;
  final _player = AudioPlayer();

  @override
  void dispose() {
    _player.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    // New orders, rider arrivals and low-stock alerts arrive in realtime.
    ref.listen(realtimeStreamProvider, (_, next) {
      final m = next.value;
      if (m == null || m.type != 'notification') return;
      ref.invalidate(activeOrdersProvider);
      ref.invalidate(dashboardProvider);
      if (m.kind == 'inventory.low_stock') ref.invalidate(productsProvider);
      if (m.alert) {
        _player.play(AssetSource('sounds/alert.wav'));
        HapticFeedback.heavyImpact();
      }
      showMessage(context, [m.title, m.body].where((s) => s.isNotEmpty).join('\n'));
    });
    final pending = ref.watch(dashboardProvider).value?['pending_accept'] as int? ?? 0;
    return Scaffold(
      body: IndexedStack(index: _tab, children: const [OrdersTab(), ProductsTab(), ReportsTab(), AccountTab()]),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: [
          NavigationDestination(icon: Badge(isLabelVisible: pending > 0, label: Text('$pending'), child: const Icon(Icons.receipt_long_outlined)), label: 'Orders'),
          const NavigationDestination(icon: Icon(Icons.inventory_2_outlined), label: 'Products'),
          const NavigationDestination(icon: Icon(Icons.bar_chart_rounded), label: 'Reports'),
          const NavigationDestination(icon: Icon(Icons.store_outlined), label: 'Store'),
        ],
      ),
    );
  }
}
