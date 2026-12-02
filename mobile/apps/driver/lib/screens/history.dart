import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

final _completedProvider = FutureProvider.autoDispose<List<Delivery>>((ref) async {
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/drivers/me/deliveries', query: {'status': 'delivered', 'limit': 50});
  return list.map((e) => Delivery.fromJson(Map<String, dynamic>.from(e as Map))).toList();
});

final _cancellationsProvider = FutureProvider.autoDispose<Map<String, dynamic>>((ref) => ref.watch(apiProvider).get<Map<String, dynamic>>('/drivers/me/cancellations'));

/// Completed trips and the list of orders the partner cancelled after pickup acceptance.
class HistoryScreen extends ConsumerWidget {
  const HistoryScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) => DefaultTabController(
        length: 2,
        child: Scaffold(
          appBar: AppBar(title: const Text('History'), bottom: const TabBar(tabs: [Tab(text: 'Completed'), Tab(text: 'Cancelled')])),
          body: TabBarView(children: [
            AsyncView(
              value: ref.watch(_completedProvider),
              onRetry: () => ref.invalidate(_completedProvider),
              builder: (list) => list.isEmpty
                  ? const EmptyState(icon: Icons.delivery_dining, title: 'No completed trips yet')
                  : ListView.separated(
                      itemCount: list.length,
                      separatorBuilder: (_, _) => const Divider(height: 1),
                      itemBuilder: (_, i) {
                        final d = list[i];
                        return ListTile(
                          title: Text('#${d.orderNumber} · ${d.storeName}'),
                          subtitle: Text('${d.subcity} · ${d.distanceKm.toStringAsFixed(1)} km · ${shortDateTime(d.deliveredAt)}'),
                          trailing: Text(etb(d.payout), style: const TextStyle(fontWeight: FontWeight.w800)),
                        );
                      },
                    ),
            ),
            AsyncView(
              value: ref.watch(_cancellationsProvider),
              onRetry: () => ref.invalidate(_cancellationsProvider),
              builder: (r) {
                final items = (r['items'] as List).cast<Map>();
                final blocked = r['is_blocked'] == true;
                return ListView(children: [
                  Card(
                    margin: const EdgeInsets.all(12),
                    color: blocked ? const Color(0xFFFDECEA) : BrandColors.lowStock,
                    child: ListTile(
                      leading: Icon(blocked ? Icons.block : Icons.warning_amber_rounded, color: blocked ? BrandColors.danger : BrandColors.warning),
                      title: Text('${r['this_week']} of ${r['limit']} cancellations this week', style: const TextStyle(fontWeight: FontWeight.w800)),
                      subtitle: Text(blocked
                          ? 'Account paused until ${shortDateTime(DateTime.tryParse('${r['blocked_until']}')?.toLocal())}'
                          : 'After ${r['limit']} cancellations in a week your account is paused for 2 days.'),
                    ),
                  ),
                  if (items.isEmpty) const EmptyState(icon: Icons.thumb_up_alt_outlined, title: 'No cancellations'),
                  for (final c in items)
                    ListTile(
                      leading: const Icon(Icons.cancel_outlined, color: BrandColors.danger),
                      title: Text('#${c['order_number']} · ${c['store_name']}'),
                      subtitle: Text('${c['reason']}\n${shortDateTime(DateTime.tryParse('${c['created_at']}')?.toLocal())}'),
                      isThreeLine: true,
                    ),
                ]);
              },
            ),
          ]),
        ),
      );
}
