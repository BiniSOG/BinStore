import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

final _reportProvider = FutureProvider.autoDispose.family<Map<String, dynamic>, String>(
  (ref, period) => ref.watch(apiProvider).get<Map<String, dynamic>>('/merchant/reports/sales', query: {'period': period}),
);

/// Daily / weekly sales summaries computed from order data.
class ReportsTab extends ConsumerStatefulWidget {
  const ReportsTab({super.key});

  @override
  ConsumerState<ReportsTab> createState() => _ReportsTabState();
}

class _ReportsTabState extends ConsumerState<ReportsTab> {
  String _period = 'daily';

  @override
  Widget build(BuildContext context) {
    final report = ref.watch(_reportProvider(_period));
    return Scaffold(
      appBar: AppBar(title: const Text('Sales reports')),
      body: RefreshIndicator(
        onRefresh: () async => ref.invalidate(_reportProvider(_period)),
        child: ListView(padding: const EdgeInsets.all(12), children: [
          SegmentedButton<String>(
            segments: const [ButtonSegment(value: 'daily', label: Text('Daily')), ButtonSegment(value: 'weekly', label: Text('Weekly'))],
            selected: {_period},
            onSelectionChanged: (v) => setState(() => _period = v.first),
          ),
          const SizedBox(height: 12),
          AsyncView(
            value: report,
            onRetry: () => ref.invalidate(_reportProvider(_period)),
            builder: (r) {
              final t = Map<String, dynamic>.from(r['totals'] as Map);
              final buckets = (r['buckets'] as List).cast<Map>().reversed.toList();
              final maxSales = buckets.fold<double>(1, (m, b) => (b['sales'] as num).toDouble() > m ? (b['sales'] as num).toDouble() : m);
              final tops = (r['top_products'] as List).cast<Map>();
              return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                GridView.count(
                  crossAxisCount: 2,
                  shrinkWrap: true,
                  physics: const NeverScrollableScrollPhysics(),
                  childAspectRatio: 2.2,
                  mainAxisSpacing: 8,
                  crossAxisSpacing: 8,
                  children: [
                    _tile('Sales', etb(t['sales'] as num)),
                    _tile('Orders', '${t['orders']}'),
                    _tile('Items sold', '${t['items']}'),
                    _tile('Avg. order', etb(t['avg_order'] as num)),
                  ],
                ),
                const SectionTitle('Breakdown'),
                if (buckets.isEmpty) const EmptyState(icon: Icons.bar_chart, title: 'No sales yet'),
                for (final b in buckets)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 6),
                    child: Row(children: [
                      SizedBox(
                        width: 90,
                        child: Text(
                          (_period == 'weekly' ? 'Wk ' : '') + DateFormat('d MMM').format(DateTime.parse('${b['period']}')),
                          style: const TextStyle(fontWeight: FontWeight.w600),
                        ),
                      ),
                      Expanded(
                        child: ClipRRect(
                          borderRadius: BorderRadius.circular(6),
                          child: LinearProgressIndicator(value: (b['sales'] as num) / maxSales, minHeight: 14, backgroundColor: BrandColors.greenSoft),
                        ),
                      ),
                      SizedBox(width: 110, child: Text(etb(b['sales'] as num), textAlign: TextAlign.right, style: const TextStyle(fontWeight: FontWeight.w700))),
                    ]),
                  ),
                const SectionTitle('Best sellers'),
                for (final p in tops)
                  ListTile(contentPadding: EdgeInsets.zero, title: Text('${p['name']}'), subtitle: Text('${p['quantity']} sold'), trailing: Text(etb(p['revenue'] as num))),
              ]);
            },
          ),
        ]),
      ),
    );
  }

  Widget _tile(String label, String value) => Card(
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisAlignment: MainAxisAlignment.center, children: [
            Text(label, style: const TextStyle(color: BrandColors.inkSoft, fontSize: 12)),
            Text(value, style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 17)),
          ]),
        ),
      );
}
