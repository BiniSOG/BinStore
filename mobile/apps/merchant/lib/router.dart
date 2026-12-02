import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'screens/home.dart';
import 'screens/product_form.dart';
import 'screens/register.dart';
import 'state.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final session = ref.watch(sessionStoreProvider);
  return GoRouter(
    refreshListenable: session,
    redirect: (context, state) {
      final atLogin = state.matchedLocation == '/login';
      if (!session.isSignedIn) return atLogin ? null : '/login';
      return atLogin ? '/' : null;
    },
    routes: [
      GoRoute(
        path: '/login',
        builder: (_, _) => const OtpLoginScreen(
          role: 'merchant',
          header: BrandHeader(tagline: 'Store Manager'),
          title: 'Manage your dark store',
          subtitle: 'Sign in with your phone or email. New stores can register after signing in.',
        ),
      ),
      GoRoute(path: '/', builder: (_, _) => const StoreGate()),
      GoRoute(path: '/register', builder: (_, _) => const RegisterScreen()),
      GoRoute(path: '/product', builder: (_, s) => ProductFormScreen(product: s.extra as Product?)),
    ],
  );
});

/// Routes the merchant by registration status: register → under review → app.
class StoreGate extends ConsumerWidget {
  const StoreGate({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final m = ref.watch(merchantProvider);
    return m.when(
      loading: () => const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (e, _) => Scaffold(body: ErrorView(message: errorMessage(e), onRetry: () => ref.invalidate(merchantProvider))),
      data: (merchant) {
        if (merchant == null) return const RegisterScreen();
        if (merchant.status == 'approved') return const HomeShell();
        return _StatusScreen(merchant: merchant);
      },
    );
  }
}

class _StatusScreen extends ConsumerWidget {
  const _StatusScreen({required this.merchant});

  final Merchant merchant;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final pending = merchant.status == 'pending';
    return Scaffold(
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: () async => ref.invalidate(merchantProvider),
          child: ListView(padding: const EdgeInsets.all(24), children: [
            const SizedBox(height: 60),
            Icon(pending ? Icons.hourglass_top_rounded : Icons.block, size: 80, color: pending ? BrandColors.warning : BrandColors.danger),
            const SizedBox(height: 16),
            Text(
              pending ? 'Your store is under review' : (merchant.status == 'suspended' ? 'Store suspended' : 'Application rejected'),
              textAlign: TextAlign.center,
              style: const TextStyle(fontSize: 24, fontWeight: FontWeight.w800),
            ),
            const SizedBox(height: 8),
            Text(
              pending ? 'Our team is verifying ${merchant.businessName}\'s KYC documents. Pull down to refresh — access is granted as soon as you are approved.' : merchant.statusReason,
              textAlign: TextAlign.center,
              style: const TextStyle(color: BrandColors.inkSoft),
            ),
            const SizedBox(height: 24),
            if (merchant.status == 'rejected') FilledButton(onPressed: () => context.push('/register'), child: const Text('Fix & resubmit')),
            TextButton(onPressed: () => ref.read(sessionStoreProvider).clear(), child: const Text('Sign out')),
          ]),
        ),
      ),
    );
  }
}
