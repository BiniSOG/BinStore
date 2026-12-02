import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:google_maps_flutter/google_maps_flutter.dart';

import '../state.dart';

/// Pickup → drop-off flow: navigate, Arrived (store notified), Picked
/// (customer notified), then complete with the customer's 4-digit OTP.
class ActiveDeliveryScreen extends ConsumerStatefulWidget {
  const ActiveDeliveryScreen({super.key});

  @override
  ConsumerState<ActiveDeliveryScreen> createState() => _ActiveDeliveryScreenState();
}

class _ActiveDeliveryScreenState extends ConsumerState<ActiveDeliveryScreen> {
  bool _busy = false;

  Future<void> _step(Delivery d, String action, String success) async {
    setState(() => _busy = true);
    final ok = await guard(context, () => ref.read(apiProvider).post<dynamic>('/deliveries/${d.id}/$action'), success: success);
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) ref.invalidate(activeDeliveryProvider);
  }

  Future<void> _complete(Delivery d) async {
    final ctrl = TextEditingController();
    String? error;
    final done = await showDialog<bool>(
      context: context,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => AlertDialog(
          title: const Text('Enter delivery code'),
          content: Column(mainAxisSize: MainAxisSize.min, children: [
            const Text('Ask the customer for the 4-digit code shown in their app.'),
            const SizedBox(height: 12),
            TextField(
              controller: ctrl,
              autofocus: true,
              maxLength: 4,
              keyboardType: TextInputType.number,
              inputFormatters: [FilteringTextInputFormatter.digitsOnly],
              textAlign: TextAlign.center,
              style: const TextStyle(fontSize: 28, letterSpacing: 12, fontWeight: FontWeight.w900),
              decoration: InputDecoration(counterText: '', errorText: error),
            ),
          ]),
          actions: [
            TextButton(onPressed: () => Navigator.pop(c, false), child: const Text('Cancel')),
            FilledButton(
              style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
              onPressed: () async {
                try {
                  await ref.read(apiProvider).post<dynamic>('/deliveries/${d.id}/complete', {'otp': ctrl.text});
                  if (c.mounted) Navigator.pop(c, true);
                } on ApiException catch (e) {
                  set(() => error = e.display); // wrong OTP → cannot complete; customer is alerted
                }
              },
              child: const Text('Complete'),
            ),
          ],
        ),
      ),
    );
    if (done == true && mounted) {
      ref.invalidate(dashboardProvider);
      ref.invalidate(activeDeliveryProvider);
      showMessage(context, 'Delivered! +${etb(d.payout)} added to your earnings');
      context.pop();
    }
  }

  Future<void> _call(Delivery d, String who) async {
    await guard(context, () async {
      final r = await ref.read(apiProvider).get<Map<String, dynamic>>('/deliveries/${d.id}/contact', query: {'who': who});
      await dial(r['dial'] as String);
    });
  }

  Future<void> _cancel(Delivery d) async {
    final reason = await showDialog<String>(
      context: context,
      builder: (c) => SimpleDialog(title: const Text('Why are you cancelling?'), children: [
        const Padding(
          padding: EdgeInsets.symmetric(horizontal: 24),
          child: Text('3 cancellations in a week pause your account for 2 days.', style: TextStyle(color: BrandColors.danger)),
        ),
        for (final r in ['Vehicle problem', 'Store not ready for too long', 'Personal emergency', 'Other'])
          SimpleDialogOption(onPressed: () => Navigator.pop(c, r), child: Text(r)),
      ]),
    );
    if (reason == null || !mounted) return;
    await guard(context, () async {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/deliveries/${d.id}/cancel', {'reason': reason});
      if (!mounted) return;
      showMessage(context, r['blocked_until'] != null ? 'Cancelled. Your account is paused for 2 days.' : 'Cancelled (${r['weekly_cancellations']}/${r['limit']} this week)');
      ref.invalidate(activeDeliveryProvider);
      ref.invalidate(dashboardProvider);
      context.pop();
    });
  }

  @override
  Widget build(BuildContext context) {
    final active = ref.watch(activeDeliveryProvider);
    return Scaffold(
      appBar: AppBar(title: const Text('Current delivery')),
      body: AsyncView(
        value: active,
        onRetry: () => ref.invalidate(activeDeliveryProvider),
        builder: (d) {
          if (d == null) return const EmptyState(icon: Icons.check_circle_outline, title: 'No active delivery');
          final toStore = d.status == 'assigned' || d.status == 'arrived';
          final store = LatLng(d.storeLat, d.storeLng);
          final drop = LatLng(d.dropLat, d.dropLng);
          return Column(children: [
            SizedBox(
              height: 240,
              child: GoogleMap(
                initialCameraPosition: CameraPosition(target: toStore ? store : drop, zoom: 14),
                myLocationEnabled: true,
                zoomControlsEnabled: false,
                markers: {
                  Marker(markerId: const MarkerId('store'), position: store, infoWindow: InfoWindow(title: d.storeName), icon: BitmapDescriptor.defaultMarkerWithHue(BitmapDescriptor.hueGreen)),
                  Marker(markerId: const MarkerId('drop'), position: drop, infoWindow: const InfoWindow(title: 'Customer')),
                },
              ),
            ),
            Expanded(
              child: ListView(padding: const EdgeInsets.all(16), children: [
                Row(children: [
                  Text('#${d.orderNumber}', style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w900)),
                  const SizedBox(width: 8),
                  StatusChip(d.status == 'picked_up' ? 'on_the_way' : 'confirmed', label: humanize(d.status)),
                  const Spacer(),
                  Text(etb(d.payout), style: const TextStyle(fontWeight: FontWeight.w900, color: BrandColors.green, fontSize: 18)),
                ]),
                const SizedBox(height: 12),
                _stop(Icons.storefront, 'Pickup', d.storeName, d.storeAddress, done: !toStore, onCall: () => _call(d, 'store'), onNav: () => navigateTo(d.storeLat, d.storeLng)),
                const SizedBox(height: 10),
                _stop(Icons.location_on, 'Drop-off', d.customerName.isEmpty ? 'Customer' : d.customerName, d.dropAddress,
                    done: false, onCall: () => _call(d, 'customer'), onNav: toStore ? null : () => navigateTo(d.dropLat, d.dropLng)),
                const SizedBox(height: 8),
                Text('${d.itemCount} items · ${d.distanceKm.toStringAsFixed(1)} km trip', style: const TextStyle(color: BrandColors.inkSoft)),
                const SizedBox(height: 20),
                if (d.status == 'assigned')
                  FilledButton(onPressed: _busy ? null : () => _step(d, 'arrived', 'Store notified that you arrived'), child: const Text('Arrived at store')),
                if (d.status == 'arrived')
                  FilledButton(onPressed: _busy ? null : () => _step(d, 'picked', 'Customer notified: order on the way'), child: const Text('Order picked up')),
                if (d.status == 'picked_up') ...[
                  OutlinedButton.icon(onPressed: () => navigateTo(d.dropLat, d.dropLng), icon: const Icon(Icons.navigation_outlined), label: const Text('Navigate to customer')),
                  const SizedBox(height: 10),
                  FilledButton(onPressed: _busy ? null : () => _complete(d), child: const Text('Complete delivery')),
                ],
                if (toStore) TextButton(onPressed: () => _cancel(d), child: const Text('Cancel this delivery', style: TextStyle(color: BrandColors.danger))),
              ]),
            ),
          ]);
        },
      ),
    );
  }

  Widget _stop(IconData icon, String label, String title, String sub, {required bool done, required VoidCallback onCall, VoidCallback? onNav}) => Card(
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Row(children: [
            Icon(done ? Icons.check_circle : icon, color: done ? BrandColors.inkFaint : BrandColors.green),
            const SizedBox(width: 12),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(label, style: const TextStyle(color: BrandColors.inkSoft, fontSize: 12)),
                Text(title, style: const TextStyle(fontWeight: FontWeight.w800)),
                if (sub.isNotEmpty) Text(sub, style: const TextStyle(color: BrandColors.inkSoft)),
              ]),
            ),
            IconButton(tooltip: 'Call (masked)', onPressed: onCall, icon: const Icon(Icons.call_outlined)),
            if (onNav != null) IconButton(tooltip: 'Navigate', onPressed: onNav, icon: const Icon(Icons.navigation, color: BrandColors.green)),
          ]),
        ),
      );
}
