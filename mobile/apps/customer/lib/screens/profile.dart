import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../ui/style.dart';

class ProfileScreen extends ConsumerWidget {
  const ProfileScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final user = ref.watch(sessionProvider)?.user;
    final unread = (ref.watch(notificationsProvider).value ?? const []).where((n) => !n.read).length;
    final orders = ref.watch(ordersProvider).value ?? const [];
    final delivered = orders.where((o) => o.status == 'delivered').length;
    return LavScaffold(
      body: SafeArea(
        bottom: false,
        child: ListView(padding: const EdgeInsets.fromLTRB(0, 12, 0, 24), children: [
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Row(children: [
              Container(
                width: 60,
                height: 60,
                decoration: const BoxDecoration(shape: BoxShape.circle, gradient: LinearGradient(colors: [Color(0xFFA855F7), Lav.primary])),
                alignment: Alignment.center,
                child: Text(
                  (user?.name.isNotEmpty == true ? user!.name.characters.first : '?').toUpperCase(),
                  style: const TextStyle(color: Colors.white, fontSize: 26, fontWeight: FontWeight.w900),
                ),
              ),
              const SizedBox(width: 14),
              Expanded(
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Text(user?.name.isNotEmpty == true ? user!.name : 'Add your name', style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w900, color: Lav.ink)),
                  Text([user?.phone, user?.email].where((e) => e != null && e.isNotEmpty).join(' · '), style: const TextStyle(color: Lav.inkSoft)),
                ]),
              ),
              RoundIconButton(icon: Icons.edit_outlined, tooltip: 'Edit profile', onTap: () => _editProfile(context, ref)),
            ]),
          ),
          const SizedBox(height: 16),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Row(children: [
              Expanded(child: _Stat(label: 'Orders', value: '${orders.length}')),
              const SizedBox(width: 12),
              Expanded(child: _Stat(label: 'Delivered', value: '$delivered')),
              const SizedBox(width: 12),
              Expanded(child: _Stat(label: 'Alerts', value: '$unread')),
            ]),
          ),
          const LavSection('Shortcuts'),
          SoftCard(
            margin: const EdgeInsets.symmetric(horizontal: 16),
            padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 6),
            child: Column(children: [
              Row(children: [
                Expanded(child: CircleTile(label: 'Orders', icon: Icons.receipt_long_rounded, index: 0, onTap: () => context.go('/orders'))),
                Expanded(child: CircleTile(label: 'Addresses', icon: Icons.home_work_outlined, index: 1, onTap: () => context.push('/addresses'))),
                Expanded(child: CircleTile(label: 'Payments', icon: Icons.account_balance_wallet_outlined, index: 2, onTap: () => context.push('/payment-methods'))),
                Expanded(child: CircleTile(label: 'Offers', icon: Icons.card_giftcard_rounded, index: 3, onTap: () => context.push('/offers'))),
              ]),
              const SizedBox(height: 10),
              Row(children: [
                Expanded(child: CircleTile(label: 'Alerts', icon: Icons.notifications_none_rounded, index: 4, onTap: () => context.push('/notifications'))),
                Expanded(child: CircleTile(label: 'Categories', icon: Icons.grid_view_rounded, index: 5, onTap: () => context.push('/categories'))),
                Expanded(child: CircleTile(label: 'Search', icon: Icons.search_rounded, index: 0, onTap: () => context.push('/search'))),
                Expanded(child: CircleTile(label: 'Cart', icon: Icons.shopping_bag_outlined, index: 1, onTap: () => context.go('/cart'))),
              ]),
            ]),
          ),
          const SizedBox(height: 20),
          const InfoBanner(
            icon: Icons.verified_user_outlined,
            title: 'Safe payments',
            body: 'Pay with TeleBirr, Chapa or ArifPay. Saved methods are stored as secure tokens.',
          ),
          const SizedBox(height: 20),
          SoftCard(
            margin: const EdgeInsets.symmetric(horizontal: 16),
            padding: EdgeInsets.zero,
            child: ListTile(
              shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(22)),
              leading: const CircleAvatar(backgroundColor: Color(0xFFFFE8EC), child: Icon(Icons.logout_rounded, color: BrandColors.danger)),
              title: const Text('Log out', style: TextStyle(color: BrandColors.danger, fontWeight: FontWeight.w700)),
              onTap: () async {
                final s = ref.read(sessionStoreProvider);
                await ref.read(apiProvider).post<dynamic>('/auth/logout', {'refresh_token': s.current?.refreshToken}).catchError((_) {});
                await s.clear();
              },
            ),
          ),
        ]),
      ),
    );
  }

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

class _Stat extends StatelessWidget {
  const _Stat({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) => SoftCard(
        padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 12),
        child: Column(children: [
          Text(value, style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w900, color: Lav.primaryDark)),
          Text(label, style: const TextStyle(color: Lav.inkSoft, fontWeight: FontWeight.w600)),
        ]),
      );
}
