import 'dart:async';

import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:url_launcher/url_launcher.dart';

import '../state.dart';
import 'cart.dart' show paymentMethods;

/// Opens the gateway's hosted checkout and waits for the outcome:
/// success → confirmation → tracking opens automatically; failure → retry.
class PaymentScreen extends ConsumerStatefulWidget {
  const PaymentScreen({super.key, required this.orderId, this.initialUrl});

  final String orderId;
  final String? initialUrl;

  @override
  ConsumerState<PaymentScreen> createState() => _PaymentScreenState();
}

class _PaymentScreenState extends ConsumerState<PaymentScreen> with WidgetsBindingObserver {
  Timer? _poll;
  String? _checkoutUrl;
  Order? _order;
  bool _retrying = false;
  bool _done = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _checkoutUrl = widget.initialUrl;
    if (_checkoutUrl != null) WidgetsBinding.instance.addPostFrameCallback((_) => _open());
    _refresh();
    _poll = Timer.periodic(const Duration(seconds: 3), (_) => _refresh());
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _poll?.cancel();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _refresh();
  }

  Future<void> _open() async {
    if (_checkoutUrl == null) return;
    await launchUrl(Uri.parse(_checkoutUrl!), mode: LaunchMode.inAppBrowserView);
  }

  Future<void> _refresh() async {
    try {
      final o = Order.fromJson(await ref.read(apiProvider).get<Map<String, dynamic>>('/orders/${widget.orderId}'));
      if (!mounted) return;
      setState(() => _order = o);
      if (o.status != 'pending_payment' && o.status != 'cancelled' && !_done) {
        _done = true;
        _poll?.cancel();
        await closeInAppWebView().catchError((_) {});
        ref.invalidate(ordersProvider);
        await Future<void>.delayed(const Duration(seconds: 2));
        if (mounted) context.pushReplacement('/track/${o.id}'); // tracking auto-opens
      }
    } catch (_) {}
  }

  Future<void> _retry(String method) async {
    setState(() => _retrying = true);
    final ok = await guard(context, () async {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/orders/${widget.orderId}/pay', {'payment_method': method});
      _checkoutUrl = (r['payment'] as Map)['checkout_url'] as String;
    });
    if (mounted) setState(() => _retrying = false);
    if (ok) await _open();
  }

  @override
  Widget build(BuildContext context) {
    final o = _order;
    final paid = o != null && o.status != 'pending_payment' && o.status != 'cancelled';
    final failed = o?.paymentStatus == 'failed';
    final expired = o?.status == 'cancelled';
    return Scaffold(
      appBar: AppBar(title: Text(o == null ? 'Payment' : 'Order #${o.number}')),
      body: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          const Spacer(),
          if (paid) ...[
            const Icon(Icons.check_circle, color: BrandColors.green, size: 96),
            const SizedBox(height: 16),
            const Text('Order confirmed!', textAlign: TextAlign.center, style: TextStyle(fontSize: 26, fontWeight: FontWeight.w900)),
            const SizedBox(height: 8),
            Text('Paid ${etb(o.total)}. Opening live tracking…', textAlign: TextAlign.center, style: const TextStyle(color: BrandColors.inkSoft)),
          ] else if (expired) ...[
            const Icon(Icons.timer_off_outlined, color: BrandColors.danger, size: 80),
            const SizedBox(height: 16),
            const Text('Payment window expired', textAlign: TextAlign.center, style: TextStyle(fontSize: 22, fontWeight: FontWeight.w800)),
            const SizedBox(height: 8),
            const Text('This order was cancelled because payment was not completed.', textAlign: TextAlign.center),
          ] else if (failed) ...[
            const Icon(Icons.error_outline, color: BrandColors.danger, size: 80),
            const SizedBox(height: 16),
            const Text('Payment failed', textAlign: TextAlign.center, style: TextStyle(fontSize: 24, fontWeight: FontWeight.w800)),
            const SizedBox(height: 8),
            const Text('No money was taken. Please retry with the same or a different method.', textAlign: TextAlign.center, style: TextStyle(color: BrandColors.inkSoft)),
          ] else ...[
            const Center(child: CircularProgressIndicator()),
            const SizedBox(height: 24),
            const Text('Waiting for payment…', textAlign: TextAlign.center, style: TextStyle(fontSize: 22, fontWeight: FontWeight.w800)),
            const SizedBox(height: 8),
            Text(o == null ? '' : 'Complete the ${etb(o.total)} payment in the ${paymentMethods[o.paymentMethod]?.$1 ?? o.paymentMethod} window.',
                textAlign: TextAlign.center, style: const TextStyle(color: BrandColors.inkSoft)),
          ],
          const Spacer(),
          if (!paid && !expired && o != null) ...[
            if (failed)
              for (final e in paymentMethods.entries)
                Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: OutlinedButton.icon(onPressed: _retrying ? null : () => _retry(e.key), icon: Icon(e.value.$2), label: Text('Retry with ${e.value.$1}')),
                )
            else
              OutlinedButton(onPressed: _open, child: const Text('Reopen payment page')),
            TextButton(
              onPressed: () async {
                final ok = await guard(context, () => ref.read(apiProvider).post<dynamic>('/orders/${widget.orderId}/cancel', {'reason': 'Cancelled at payment'}));
                if (ok && context.mounted) context.go('/');
              },
              child: const Text('Cancel order'),
            ),
          ],
          if (expired) FilledButton(onPressed: () => context.go('/'), child: const Text('Back to shopping')),
        ]),
      ),
    );
  }
}
