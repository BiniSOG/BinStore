import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../ui/style.dart';

class AddressesScreen extends ConsumerWidget {
  const AddressesScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final list = ref.watch(addressesProvider);
    final current = ref.watch(currentAddressProvider);
    return LavScaffold(
      appBar: AppBar(title: const Text('Saved addresses')),
      floatingActionButton: FloatingActionButton.extended(onPressed: () => context.push('/addresses/new'), icon: const Icon(Icons.add), label: const Text('Add address')),
      body: AsyncView(
        value: list,
        onRetry: () => ref.invalidate(addressesProvider),
        builder: (items) => ListView(padding: const EdgeInsets.all(12), children: [
          for (final a in items)
            Card(
              margin: const EdgeInsets.only(bottom: 10),
              child: ListTile(
                leading: Icon(a.label == 'Work' ? Icons.work_outline : Icons.home_outlined, color: Lav.primary),
                title: Row(children: [
                  Text(a.label, style: const TextStyle(fontWeight: FontWeight.w700)),
                  if (a.isDefault) const Padding(padding: EdgeInsets.only(left: 8), child: StatusChip('approved', label: 'Default')),
                ]),
                subtitle: Text('${a.short}\n${a.source == 'gps' ? 'Located by GPS' : 'Entered manually'}'),
                isThreeLine: true,
                selected: current?.id == a.id,
                onTap: () {
                  ref.read(selectedAddressIdProvider.notifier).select(a.id);
                  context.pop();
                },
                trailing: PopupMenuButton<String>(
                  onSelected: (v) async {
                    if (v == 'edit') {
                      context.push('/addresses/edit', extra: a);
                    } else if (v == 'delete') {
                      final ok = await guard(context, () => ref.read(apiProvider).delete<dynamic>('/users/me/addresses/${a.id}'));
                      if (ok) ref.invalidate(addressesProvider);
                    }
                  },
                  itemBuilder: (_) => const [PopupMenuItem(value: 'edit', child: Text('Edit')), PopupMenuItem(value: 'delete', child: Text('Delete'))],
                ),
              ),
            ),
        ]),
      ),
    );
  }
}
