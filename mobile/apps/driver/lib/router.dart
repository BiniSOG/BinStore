import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'screens/active_delivery.dart';
import 'screens/auth.dart';
import 'screens/earnings.dart';
import 'screens/history.dart';
import 'screens/home.dart';
import 'screens/kyc.dart';
import 'state.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final session = ref.watch(sessionStoreProvider);
  return GoRouter(
    refreshListenable: session,
    redirect: (context, state) {
      final loc = state.matchedLocation;
      final public = loc == '/login' || loc == '/signup' || loc == '/set-pin';
      if (!session.isSignedIn) return public ? null : '/login';
      return public ? '/' : null;
    },
    routes: [
      GoRoute(path: '/login', builder: (_, _) => const PinLoginScreen()),
      GoRoute(
        path: '/signup',
        builder: (context, _) => OtpLoginScreen(
          role: 'driver',
          allowEmail: false,
          header: const BrandHeader(tagline: 'Delivery Partner'),
          title: 'Verify your phone',
          subtitle: 'New partners and PIN resets start with a one-time code.',
          onPinSetup: (token) => context.go('/set-pin', extra: token),
        ),
      ),
      GoRoute(path: '/set-pin', builder: (_, s) => SetPinScreen(setupToken: s.extra as String? ?? '')),
      GoRoute(path: '/', builder: (_, _) => const DriverGate()),
      GoRoute(path: '/delivery', builder: (_, _) => const ActiveDeliveryScreen()),
      GoRoute(path: '/earnings', builder: (_, _) => const EarningsScreen()),
      GoRoute(path: '/history', builder: (_, _) => const HistoryScreen()),
    ],
  );
});

/// First login forces KYC upload; deliveries unlock once KYC is approved.
class DriverGate extends ConsumerWidget {
  const DriverGate({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final me = ref.watch(driverProvider);
    return me.when(
      loading: () => const Scaffold(body: Center(child: CircularProgressIndicator())),
      error: (e, _) => Scaffold(body: ErrorView(message: errorMessage(e), onRetry: () => ref.invalidate(driverProvider))),
      data: (r) {
        final driver = Map<String, dynamic>.from(r['driver'] as Map);
        if (r['kyc_required'] == true) return KycScreen(driver: driver);
        if (driver['kyc_status'] == 'pending') return const KycPendingScreen();
        return const HomeScreen();
      },
    );
  }
}
