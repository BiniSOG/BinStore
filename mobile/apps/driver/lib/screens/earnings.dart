import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

final _earningsProvider = FutureProvider.autoDispose<Map<String, dynamic>>((ref) => ref.watch(apiProvider).get<Map<String, dynamic>>('/drivers/me/earnings'));
final _statementsProvider = FutureProvider.autoDispose<List<dynamic>>((ref) => ref.watch(apiProvider).get<List<dynamic>>('/drivers/me/statements'));

/// Per-order earnings (base pay, incentives, tips) and weekly statements.
class EarningsScreen extends ConsumerWidget {
  const EarningsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) => DefaultTabController(
        length: 2,
        child: Scaffold(
          appBar: AppBar(title: const Text('Earnings'), bottom: const TabBar(tabs: [Tab(text: 'This week'), Tab(text: 'Weekly statements')])),
          body: TabBarView(children: [
            AsyncView(
              value: ref.watch(_earningsProvider),
              onRetry: () => ref.invalidate(_earningsProvider),
              builder: (e) {
                final s = Map<String, dynamic>.from(e['summary'] as Map);
                final items = (e['items'] as List).cast<Map>();
                return RefreshIndicator(
                  onRefresh: () async => ref.invalidate(_earningsProvider),
                  child: ListView(padding: const EdgeInsets.all(16), children: [
                    Card(
                      color: BrandColors.green,
                      child: Padding(
                        padding: const EdgeInsets.all(20),
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                          const Text('Since Monday', style: TextStyle(color: Colors.white70)),
                          Text(etb(s['total'] as num), style: const TextStyle(color: Colors.white, fontSize: 32, fontWeight: FontWeight.w900)),
                          Text('${s['trips']} trips', style: const TextStyle(color: Colors.white70)),
                        ]),
                      ),
                    ),
                    const SizedBox(height: 12),
                    Card(
                      child: Padding(
                        padding: const EdgeInsets.all(16),
                        child: Column(children: [
                          KeyValueRow('Base pay', etb(s['base_pay'] as num)),
                          KeyValueRow('Incentives', etb(s['incentives'] as num)),
                          KeyValueRow('Tips', etb(s['tips'] as num)),
                        ]),
                      ),
                    ),
                    const SectionTitle('Per order'),
                    if (items.isEmpty) const EmptyState(icon: Icons.receipt_outlined, title: 'No trips yet this week'),
                    for (final i in items)
                      Card(
                        margin: const EdgeInsets.only(bottom: 8),
                        child: ListTile(
                          title: Text('#${i['order_number']} · ${(i['distance_km'] as num).toStringAsFixed(1)} km'),
                          subtitle: Text('Base ${etb(i['base_pay'] as num)} · Incentive ${etb(i['incentive'] as num)} · Tip ${etb(i['tip'] as num)}\n'
                              '${shortDateTime(DateTime.tryParse('${i['created_at']}')?.toLocal())}'),
                          isThreeLine: true,
                          trailing: Text(etb(i['total'] as num), style: const TextStyle(fontWeight: FontWeight.w900)),
                        ),
                      ),
                  ]),
                );
              },
            ),
            AsyncView(
              value: ref.watch(_statementsProvider),
              onRetry: () => ref.invalidate(_statementsProvider),
              builder: (list) => list.isEmpty
                  ? const EmptyState(icon: Icons.description_outlined, title: 'No statements yet', subtitle: 'A statement for the previous week is available every Monday.')
                  : ListView(padding: const EdgeInsets.all(16), children: [
                      for (final st in list.cast<Map>())
                        Card(
                          margin: const EdgeInsets.only(bottom: 10),
                          child: ExpansionTile(
                            title: Text('${shortDate(DateTime.tryParse('${st['week_start']}'))} – ${shortDate(DateTime.tryParse('${st['week_end']}'))}', style: const TextStyle(fontWeight: FontWeight.w700)),
                            subtitle: Text('${st['trips']} trips'),
                            trailing: Text(etb(st['total'] as num), style: const TextStyle(fontWeight: FontWeight.w900)),
                            childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
                            children: [
                              KeyValueRow('Distance', '${(st['distance_km'] as num).toStringAsFixed(1)} km'),
                              KeyValueRow('Base pay', etb(st['base_pay'] as num)),
                              KeyValueRow('Incentives', etb(st['incentives'] as num)),
                              KeyValueRow('Tips', etb(st['tips'] as num)),
                            ],
                          ),
                        ),
                    ]),
            ),
          ]),
        ),
      );
}
