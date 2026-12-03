import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'screens/address_form.dart';
import 'screens/categories.dart';
import 'screens/offers.dart';
import 'ui/shell.dart';
import 'screens/addresses.dart';
import 'screens/cart.dart';
import 'screens/category.dart';
import 'screens/home.dart';
import 'screens/notifications.dart';
import 'screens/order_detail.dart';
import 'screens/orders.dart';
import 'screens/payment.dart';
import 'screens/payment_methods.dart';
import 'screens/profile.dart';
import 'screens/search.dart';
import 'screens/tracking.dart';
import 'state.dart';

final rootNavigatorKey = GlobalKey<NavigatorState>();

final routerProvider = Provider<GoRouter>((ref) {
  final session = ref.watch(sessionStoreProvider);
  return GoRouter(
    navigatorKey: rootNavigatorKey,
    refreshListenable: session,
    redirect: (context, state) {
      final atLogin = state.matchedLocation == '/login';
      if (!session.isSignedIn) return atLogin ? null : '/login';
      if (atLogin) return '/';
      return null;
    },
    routes: [
      GoRoute(
        path: '/login',
        builder: (_, _) => const OtpLoginScreen(
          role: 'customer',
          header: BrandHeader(tagline: 'Groceries in minutes'),
          title: 'Log in or sign up',
          subtitle: 'We will send you a one-time code to verify your number.',
        ),
      ),
      StatefulShellRoute.indexedStack(
        builder: (_, _, shell) => AppShell(shell: shell),
        branches: [
          StatefulShellBranch(routes: [GoRoute(path: '/', builder: (_, _) => const HomeScreen())]),
          StatefulShellBranch(routes: [GoRoute(path: '/orders', builder: (_, _) => const OrdersScreen())]),
          StatefulShellBranch(routes: [GoRoute(path: '/cart', builder: (_, _) => const CartScreen())]),
          StatefulShellBranch(routes: [GoRoute(path: '/profile', builder: (_, _) => const ProfileScreen())]),
        ],
      ),
      GoRoute(path: '/search', builder: (_, s) => SearchScreen(initial: s.uri.queryParameters['q'] ?? '')),
      GoRoute(path: '/categories', builder: (_, _) => const CategoriesScreen()),
      GoRoute(path: '/offers', builder: (_, _) => const OffersScreen()),
      GoRoute(path: '/category/:id', builder: (_, s) => CategoryScreen(categoryId: s.pathParameters['id']!, title: s.uri.queryParameters['name'] ?? '')),
      GoRoute(path: '/pay/:orderId', builder: (_, s) => PaymentScreen(orderId: s.pathParameters['orderId']!, initialUrl: s.extra as String?)),
      GoRoute(path: '/order/:id', builder: (_, s) => OrderDetailScreen(orderId: s.pathParameters['id']!)),
      GoRoute(path: '/track/:id', builder: (_, s) => TrackingScreen(orderId: s.pathParameters['id']!)),
      GoRoute(path: '/addresses', builder: (_, _) => const AddressesScreen()),
      GoRoute(path: '/addresses/new', builder: (_, s) => AddressFormScreen(firstTime: s.uri.queryParameters['first'] == '1')),
      GoRoute(path: '/addresses/edit', builder: (_, s) => AddressFormScreen(existing: s.extra as Address?)),
      GoRoute(path: '/payment-methods', builder: (_, _) => const PaymentMethodsScreen()),
      GoRoute(path: '/notifications', builder: (_, _) => const NotificationsScreen()),
    ],
  );
});

/// Shows realtime notifications as banners and refreshes affected data.
class RealtimeListener extends ConsumerWidget {
  const RealtimeListener({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    ref.listen(realtimeStreamProvider, (_, next) {
      final m = next.value;
      if (m == null) return;
      final orderId = m.payload['order_id'] as String?;
      if (orderId != null && m.type == 'notification') {
        ref.invalidate(orderProvider(orderId));
        ref.invalidate(ordersProvider);
      }
      if (m.type != 'notification') return;
      ref.invalidate(notificationsProvider);
      final ctx = rootNavigatorKey.currentContext;
      if (ctx == null || m.title.isEmpty) return;
      ScaffoldMessenger.of(ctx).showSnackBar(SnackBar(
        content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(m.title, style: const TextStyle(fontWeight: FontWeight.w700)),
          if (m.body.isNotEmpty) Text(m.body),
        ]),
        backgroundColor: m.kind == 'delivery.otp_failed' ? BrandColors.danger : BrandColors.ink,
        duration: const Duration(seconds: 5),
        action: orderId == null ? null : SnackBarAction(label: 'VIEW', onPressed: () => GoRouter.of(ctx).push('/track/$orderId')),
      ));
    });
    return child;
  }
}
