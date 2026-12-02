import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../state.dart';

final _earningsProvider = FutureProvider.autoDispose<Map<String, dynamic>>((ref) => ref.watch(apiProvider).get<Map<String, dynamic>>('/merchant/earnings'));
final _payoutsProvider = FutureProvider.autoDispose<List<dynamic>>((ref) => ref.watch(apiProvider).get<List<dynamic>>('/merchant/payouts'));

/// Store availability, preparation time, earnings and payouts.
class AccountTab extends ConsumerWidget {
  const AccountTab({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final m = ref.watch(merchantProvider).value;
    final earnings = ref.watch(_earningsProvider);
    final payouts = ref.watch(_payoutsProvider).value ?? const [];
    if (m == null) return const Center(child: CircularProgressIndicator());
    Future<void> update(Map<String, dynamic> body) async {
      final ok = await guard(context, () => ref.read(apiProvider).patch<dynamic>('/merchants/me', body));
      if (ok) ref.invalidate(merchantProvider);
    }

    return Scaffold(
      appBar: AppBar(title: Text(m.businessName)),
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(_earningsProvider);
          ref.invalidate(_payoutsProvider);
          ref.invalidate(merchantProvider);
        },
        child: ListView(padding: const EdgeInsets.all(12), children: [
          Card(
            child: SwitchListTile(
              value: m.isOpen,
              onChanged: (v) => update({'is_open': v}),
              title: Text(m.isOpen ? 'Store is open' : 'Store is closed', style: const TextStyle(fontWeight: FontWeight.w800)),
              subtitle: Text(m.isOpen ? 'Accepting orders' : 'Hidden from customers'),
            ),
          ),
          const SizedBox(height: 8),
          Card(
            child: ListTile(
              title: const Text('Preparation time'),
              subtitle: const Text('Used for delivery ETAs'),
              trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                IconButton(onPressed: m.prepMinutes > 1 ? () => update({'prep_minutes': m.prepMinutes - 1}) : null, icon: const Icon(Icons.remove_circle_outline)),
                Text('${m.prepMinutes} min', style: const TextStyle(fontWeight: FontWeight.w800)),
                IconButton(onPressed: () => update({'prep_minutes': m.prepMinutes + 1}), icon: const Icon(Icons.add_circle_outline)),
              ]),
            ),
          ),
          SectionTitle('Earnings · ${(m.commissionRate * 100).toStringAsFixed(1)}% commission'),
          AsyncView(
            value: earnings,
            builder: (e) {
              final s = Map<String, dynamic>.from(e['summary'] as Map);
              return Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(children: [
                    KeyValueRow('Sales', etb(s['gross_sales'] as num)),
                    KeyValueRow('Commission', '− ${etb(s['commission'] as num)}'),
                    KeyValueRow('Refunds', '− ${etb(s['refunds'] as num)}'),
                    const Divider(),
                    KeyValueRow('Next payout', etb(s['unsettled'] as num), bold: true),
                    KeyValueRow('Paid out so far', etb(s['paid_out'] as num)),
                  ]),
                ),
              );
            },
          ),
          const SectionTitle('Payouts'),
          if (payouts.isEmpty) const Padding(padding: EdgeInsets.all(8), child: Text('No payouts yet.', style: TextStyle(color: BrandColors.inkSoft))),
          for (final p in payouts.cast<Map>())
            Card(
              margin: const EdgeInsets.only(bottom: 8),
              child: ListTile(
                title: Text(etb(p['net_amount'] as num), style: const TextStyle(fontWeight: FontWeight.w800)),
                subtitle: Text('${shortDate(DateTime.tryParse('${p['period_start']}'))} – ${shortDate(DateTime.tryParse('${p['period_end']}'))}${'${p['reference']}'.isEmpty ? '' : '\nRef ${p['reference']}'}'),
                trailing: StatusChip('${p['status']}', label: humanize('${p['status']}')),
              ),
            ),
          const SizedBox(height: 16),
          OutlinedButton.icon(
            onPressed: () => ref.read(sessionStoreProvider).clear(),
            icon: const Icon(Icons.logout, color: BrandColors.danger),
            label: const Text('Sign out', style: TextStyle(color: BrandColors.danger)),
          ),
        ]),
      ),
    );
  }
}
