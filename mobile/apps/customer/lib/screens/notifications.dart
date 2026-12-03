import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../ui/style.dart';

class NotificationsScreen extends ConsumerWidget {
  const NotificationsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final list = ref.watch(notificationsProvider);
    return LavScaffold(
      appBar: AppBar(title: const Text('Notifications'), actions: [
        TextButton(
          onPressed: () async {
            await ref.read(apiProvider).post<dynamic>('/notifications/read-all');
            ref.invalidate(notificationsProvider);
          },
          child: const Text('Mark all read'),
        ),
      ]),
      body: AsyncView(
        value: list,
        onRetry: () => ref.invalidate(notificationsProvider),
        builder: (items) => items.isEmpty
            ? const EmptyState(icon: Icons.notifications_none, title: 'No notifications yet')
            : ListView.separated(
                itemCount: items.length,
                separatorBuilder: (_, _) => const Divider(height: 1),
                itemBuilder: (_, i) {
                  final n = items[i];
                  return ListTile(
                    tileColor: n.read ? null : Lav.primarySoft.withValues(alpha: 0.5),
                    leading: Icon(n.type.startsWith('payment') ? Icons.payments_outlined : Icons.local_shipping_outlined, color: Lav.primary),
                    title: Text(n.title, style: TextStyle(fontWeight: n.read ? FontWeight.w500 : FontWeight.w800)),
                    subtitle: Text('${n.body}\n${shortDateTime(n.createdAt)}'),
                    isThreeLine: true,
                    onTap: () {
                      ref.read(apiProvider).post<dynamic>('/notifications/${n.id}/read').ignore();
                      final orderId = n.data['order_id'];
                      if (orderId != null) context.push('/order/$orderId');
                    },
                  );
                },
              ),
      ),
    );
  }
}
