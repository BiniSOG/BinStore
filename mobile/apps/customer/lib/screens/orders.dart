import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../ui/style.dart';

class OrdersScreen extends ConsumerWidget {
  const OrdersScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final orders = ref.watch(ordersProvider);
    return LavScaffold(
      appBar: AppBar(title: const Text('My orders')),
      body: RefreshIndicator(
        onRefresh: () async => ref.invalidate(ordersProvider),
        child: AsyncView(
          value: orders,
          onRetry: () => ref.invalidate(ordersProvider),
          builder: (list) => list.isEmpty
              ? ListView(children: const [EmptyState(icon: Icons.receipt_long_outlined, title: 'No orders yet', subtitle: 'Your order history will appear here.')])
              : ListView.separated(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
                  itemCount: list.length,
                  separatorBuilder: (_, _) => const SizedBox(height: 10),
                  itemBuilder: (_, i) {
                    final o = list[i];
                    return Card(
                      child: InkWell(
                        borderRadius: BorderRadius.circular(20),
                        onTap: () => context.push(o.isActive && o.status != 'pending_payment' ? '/track/${o.id}' : '/order/${o.id}'),
                        child: Padding(
                          padding: const EdgeInsets.all(14),
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Row(children: [
                              CircleAvatar(
                                radius: 22,
                                backgroundColor: statusColor(o.status).withValues(alpha: 0.12),
                                child: Icon(o.isActive ? Icons.delivery_dining_rounded : (o.status == 'delivered' ? Icons.check_rounded : Icons.close_rounded), color: statusColor(o.status)),
                              ),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                                  Text('#${o.number}', style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 16)),
                                  Text(o.storeName, style: const TextStyle(color: Lav.inkSoft)),
                                ]),
                              ),
                              StatusChip(o.status),
                            ]),
                            const SizedBox(height: 8),
                            Text(o.items.map((e) => '${e.quantity}× ${e.name}').join(', '), maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Lav.inkSoft)),
                            const SizedBox(height: 8),
                            Row(children: [
                              Text(shortDateTime(o.placedAt ?? o.createdAt), style: const TextStyle(color: Lav.inkFaint, fontSize: 12)),
                              const Spacer(),
                              Text(etb(o.total), style: const TextStyle(fontWeight: FontWeight.w800)),
                            ]),
                            if (o.status == 'delivered' && o.rating == null)
                              const Padding(padding: EdgeInsets.only(top: 6), child: Text('★ Rate this order', style: TextStyle(color: Lav.primary, fontWeight: FontWeight.w700))),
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
