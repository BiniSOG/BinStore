import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

class ProfileScreen extends ConsumerWidget {
  const ProfileScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final user = ref.watch(sessionProvider)?.user;
    return Scaffold(
      appBar: AppBar(title: const Text('Account')),
      body: ListView(children: [
        ListTile(
          leading: const CircleAvatar(radius: 26, backgroundColor: BrandColors.greenSoft, child: Icon(Icons.person, color: BrandColors.green)),
          title: Text(user?.name.isNotEmpty == true ? user!.name : 'Add your name', style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 18)),
          subtitle: Text([user?.phone, user?.email].where((e) => e != null && e.isNotEmpty).join(' · ')),
          trailing: const Icon(Icons.edit_outlined),
          onTap: () => _editProfile(context, ref),
        ),
        const Divider(),
        _tile(context, Icons.receipt_long_outlined, 'Order history', '/orders'),
        _tile(context, Icons.location_on_outlined, 'Saved addresses', '/addresses'),
        _tile(context, Icons.account_balance_wallet_outlined, 'Payment methods', '/payment-methods'),
        _tile(context, Icons.notifications_none, 'Notifications', '/notifications'),
        const Divider(),
        ListTile(
          leading: const Icon(Icons.logout, color: BrandColors.danger),
          title: const Text('Log out', style: TextStyle(color: BrandColors.danger)),
          onTap: () async {
            final s = ref.read(sessionStoreProvider);
            await ref.read(apiProvider).post<dynamic>('/auth/logout', {'refresh_token': s.current?.refreshToken}).catchError((_) {});
            await s.clear();
          },
        ),
      ]),
    );
  }

  Widget _tile(BuildContext context, IconData icon, String title, String path) =>
      ListTile(leading: Icon(icon), title: Text(title), trailing: const Icon(Icons.chevron_right), onTap: () => context.push(path));

  Future<void> _editProfile(BuildContext context, WidgetRef ref) async {
    final user = ref.read(sessionProvider)?.user;
    final name = TextEditingController(text: user?.name);
    final email = TextEditingController(text: user?.email);
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (c) => Padding(
        padding: EdgeInsets.fromLTRB(16, 0, 16, MediaQuery.viewInsetsOf(c).bottom + 16),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          TextField(controller: name, decoration: const InputDecoration(labelText: 'Full name')),
          const SizedBox(height: 12),
          TextField(controller: email, keyboardType: TextInputType.emailAddress, decoration: const InputDecoration(labelText: 'Email')),
          const SizedBox(height: 16),
          FilledButton(
            onPressed: () async {
              final ok = await guard(c, () async {
                final r = await ref.read(apiProvider).patch<Map<String, dynamic>>('/users/me', {'name': name.text.trim(), 'email': email.text.trim()});
                await ref.read(sessionStoreProvider).updateUser(AppUser.fromJson(r));
              });
              if (ok && c.mounted) Navigator.pop(c);
            },
            child: const Text('Save'),
          ),
        ]),
      ),
    );
  }
}
