import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';

class OrdersScreen extends ConsumerWidget {
  const OrdersScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final orders = ref.watch(ordersProvider);
    return Scaffold(
      appBar: AppBar(title: const Text('My orders')),
      body: RefreshIndicator(
        onRefresh: () async => ref.invalidate(ordersProvider),
        child: AsyncView(
          value: orders,
          onRetry: () => ref.invalidate(ordersProvider),
          builder: (list) => list.isEmpty
              ? ListView(children: const [EmptyState(icon: Icons.receipt_long_outlined, title: 'No orders yet', subtitle: 'Your order history will appear here.')])
              : ListView.separated(
                  padding: const EdgeInsets.all(12),
                  itemCount: list.length,
                  separatorBuilder: (_, _) => const SizedBox(height: 10),
                  itemBuilder: (_, i) {
                    final o = list[i];
                    return Card(
                      child: InkWell(
                        borderRadius: BorderRadius.circular(16),
                        onTap: () => context.push(o.isActive && o.status != 'pending_payment' ? '/track/${o.id}' : '/orders/${o.id}'),
                        child: Padding(
                          padding: const EdgeInsets.all(14),
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Row(children: [
                              Expanded(child: Text('#${o.number} · ${o.storeName}', style: const TextStyle(fontWeight: FontWeight.w700))),
                              StatusChip(o.status),
                            ]),
                            const SizedBox(height: 8),
                            Text(o.items.map((e) => '${e.quantity}× ${e.name}').join(', '), maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(color: BrandColors.inkSoft)),
                            const SizedBox(height: 8),
                            Row(children: [
                              Text(shortDateTime(o.placedAt ?? o.createdAt), style: const TextStyle(color: BrandColors.inkFaint, fontSize: 12)),
                              const Spacer(),
                              Text(etb(o.total), style: const TextStyle(fontWeight: FontWeight.w800)),
                            ]),
                            if (o.status == 'delivered' && o.rating == null)
                              const Padding(padding: EdgeInsets.only(top: 6), child: Text('★ Rate this order', style: TextStyle(color: BrandColors.green, fontWeight: FontWeight.w700))),
                          ]),
                        ),
                      ),
                    );
                  },
                ),
        ),
      ),
    );
  }
}
