import 'dart:async';

import 'package:audioplayers/audioplayers.dart';
import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';

/// Dashboard: online status, today's trips & earnings, and incoming offers.
/// While online the app reports its location every 15 s and polls for offers;
/// offers also arrive instantly over the realtime channel.
class HomeScreen extends ConsumerStatefulWidget {
  const HomeScreen({super.key});

  @override
  ConsumerState<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends ConsumerState<HomeScreen> {
  Timer? _locationTimer;
  Timer? _offerTimer;
  bool _toggling = false;
  bool _offerOpen = false;

  @override
  void dispose() {
    _stopLoops();
    super.dispose();
  }

  void _startLoops() {
    _locationTimer ??= Timer.periodic(const Duration(seconds: 15), (_) => _sendLocation());
    _offerTimer ??= Timer.periodic(const Duration(seconds: 5), (_) => _checkOffer());
    _sendLocation();
    _checkOffer();
  }

  void _stopLoops() {
    _locationTimer?.cancel();
    _offerTimer?.cancel();
    _locationTimer = _offerTimer = null;
  }

  Future<void> _sendLocation() async {
    final p = await currentPosition();
    if (p == null) return;
    try {
      await ref.read(apiProvider).post<dynamic>('/drivers/me/location', {'lat': p.latitude, 'lng': p.longitude, 'heading': p.heading});
    } catch (_) {}
  }

  Future<void> _checkOffer() async {
    if (_offerOpen || !mounted) return;
    try {
      final r = await ref.read(apiProvider).get<Map<String, dynamic>>('/drivers/me/offer');
      if (r['offer'] == null || !mounted || _offerOpen) return;
      final offer = Offer.fromJson(Map<String, dynamic>.from(r['offer'] as Map));
      _offerOpen = true;
      final accepted = await showModalBottomSheet<bool>(
        context: context,
        isDismissible: false,
        enableDrag: false,
        isScrollControlled: true,
        builder: (_) => OfferSheet(offer: offer),
      );
      _offerOpen = false;
      if (accepted == true && mounted) {
        ref.invalidate(activeDeliveryProvider);
        context.push('/delivery'); // navigation screen opens on accept
      }
    } catch (_) {
      _offerOpen = false;
    }
  }

  Future<void> _setOnline(bool online) async {
    setState(() => _toggling = true);
    final p = online ? await currentPosition() : null;
    if (online && p == null && mounted) {
      showMessage(context, 'Turn on location to go online', error: true);
      setState(() => _toggling = false);
      return;
    }
    if (!mounted) return;
    final ok = await guard(context, () => ref.read(apiProvider).post<dynamic>('/drivers/me/status', {'online': online, 'lat': ?p?.latitude, 'lng': ?p?.longitude}));
    if (!mounted) return;
    setState(() => _toggling = false);
    if (ok) {
      online ? _startLoops() : _stopLoops();
      ref.invalidate(dashboardProvider);
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(realtimeStreamProvider, (_, next) {
      final m = next.value;
      if (m == null || m.type != 'notification') return;
      ref.invalidate(dashboardProvider);
      ref.invalidate(activeDeliveryProvider);
      if (m.kind == 'delivery.offer') {
        _checkOffer();
      } else if (m.title.isNotEmpty) {
        if (m.alert) HapticFeedback.heavyImpact();
        showMessage(context, [m.title, m.body].where((s) => s.isNotEmpty).join('\n'));
      }
    });
    final dash = ref.watch(dashboardProvider);
    final active = ref.watch(activeDeliveryProvider).value;
    return Scaffold(
      appBar: AppBar(title: const Text('BinStore Partner'), actions: [
        IconButton(tooltip: 'Earnings', onPressed: () => context.push('/earnings'), icon: const Icon(Icons.account_balance_wallet_outlined)),
        IconButton(tooltip: 'History', onPressed: () => context.push('/history'), icon: const Icon(Icons.history)),
        PopupMenuButton<String>(
          onSelected: (_) async {
            await _setOnline(false);
            await ref.read(sessionStoreProvider).clear();
          },
          itemBuilder: (_) => const [PopupMenuItem(value: 'logout', child: Text('Log out'))],
        ),
      ]),
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(dashboardProvider);
          ref.invalidate(activeDeliveryProvider);
        },
        child: AsyncView(
          value: dash,
          onRetry: () => ref.invalidate(dashboardProvider),
          builder: (d) {
            final driver = Map<String, dynamic>.from(d['driver'] as Map);
            final online = driver['is_online'] == true;
            final blocked = driver['is_blocked'] == true;
            if (online) _startLoops();
            return ListView(padding: const EdgeInsets.all(16), children: [
              Card(
                color: online ? BrandColors.green : Colors.white,
                child: SwitchListTile(
                  value: online,
                  onChanged: _toggling || blocked ? null : _setOnline,
                  title: Text(online ? 'You are online' : 'You are offline', style: TextStyle(fontWeight: FontWeight.w900, fontSize: 18, color: online ? Colors.white : BrandColors.ink)),
                  subtitle: Text(
                    blocked
                        ? 'Blocked until ${shortDateTime(DateTime.tryParse('${driver['blocked_until']}')?.toLocal())} (3 cancellations this week)'
                        : online
                            ? 'Waiting for orders nearby…'
                            : 'Go online to receive orders',
                    style: TextStyle(color: online ? Colors.white70 : (blocked ? BrandColors.danger : BrandColors.inkSoft)),
                  ),
                ),
              ),
              if (active != null) ...[
                const SizedBox(height: 12),
                Card(
                  color: BrandColors.yellow,
                  child: ListTile(
                    leading: const Icon(Icons.delivery_dining, size: 32),
                    title: Text('Order #${active.orderNumber}', style: const TextStyle(fontWeight: FontWeight.w800)),
                    subtitle: Text('${humanize(active.status)} · ${active.storeName}'),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () => context.push('/delivery'),
                  ),
                ),
              ],
              const SectionTitle('Today'),
              Row(children: [
                _stat('Trips', '${d['today_trips']}'),
                const SizedBox(width: 10),
                _stat('Earnings', etb(d['today_earnings'] as num)),
              ]),
              const SizedBox(height: 10),
              Row(children: [
                _stat('This week', etb(d['week_earnings'] as num)),
                const SizedBox(width: 10),
                _stat('Completed trips', '${d['total_trips']}'),
              ]),
              const SizedBox(height: 10),
              Card(
                child: ListTile(
                  leading: Icon(Icons.cancel_outlined, color: (d['week_cancellations'] as int) > 0 ? BrandColors.warning : BrandColors.inkFaint),
                  title: Text('${d['week_cancellations']} of ${d['cancellation_limit']} cancellations this week'),
                  subtitle: const Text('Reaching the limit pauses your account for 2 days.'),
                  onTap: () => context.push('/history'),
                ),
              ),
            ]);
          },
        ),
      ),
    );
  }

  Widget _stat(String label, String value) => Expanded(
        child: Card(
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(label, style: const TextStyle(color: BrandColors.inkSoft)),
              const SizedBox(height: 4),
              Text(value, style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 20)),
            ]),
          ),
        ),
      );
}

/// New order alert with payout details; must be answered within the countdown
/// or it is reallocated to another partner.
class OfferSheet extends ConsumerStatefulWidget {
  const OfferSheet({super.key, required this.offer});

  final Offer offer;

  @override
  ConsumerState<OfferSheet> createState() => _OfferSheetState();
}

class _OfferSheetState extends ConsumerState<OfferSheet> {
  final _player = AudioPlayer();
  late Timer _tick;
  late final int _total = widget.offer.expiresAt.difference(DateTime.now()).inSeconds.clamp(1, 60);
  int _left = 0;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _left = _total;
    _player.setReleaseMode(ReleaseMode.loop);
    _player.play(AssetSource('sounds/alert.wav'));
    HapticFeedback.heavyImpact();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      final left = widget.offer.expiresAt.difference(DateTime.now()).inSeconds;
      if (left <= 0) {
        _close(false); // timeout → reallocated by the server
      } else {
        setState(() => _left = left);
      }
    });
  }

  void _close(bool accepted) {
    _tick.cancel();
    _player.stop();
    if (mounted) Navigator.of(context).pop(accepted);
  }

  @override
  void dispose() {
    _tick.cancel();
    _player.dispose();
    super.dispose();
  }

  Future<void> _respond(bool accept) async {
    setState(() => _busy = true);
    _player.stop();
    final ok = await guard(context, () => ref.read(apiProvider).post<dynamic>('/offers/${widget.offer.id}/${accept ? 'accept' : 'reject'}'));
    _close(accept && ok);
  }

  @override
  Widget build(BuildContext context) {
    final d = widget.offer.delivery;
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Row(children: [
            const Text('New order!', style: TextStyle(fontSize: 24, fontWeight: FontWeight.w900)),
            const Spacer(),
            SizedBox(
              width: 52,
              height: 52,
              child: Stack(alignment: Alignment.center, children: [
                CircularProgressIndicator(value: _left / _total, strokeWidth: 5, color: _left <= 8 ? BrandColors.danger : BrandColors.green),
                Text('$_left', style: const TextStyle(fontWeight: FontWeight.w900, fontSize: 18)),
              ]),
            ),
          ]),
          const SizedBox(height: 8),
          Text(etb(d.payout), style: const TextStyle(fontSize: 34, fontWeight: FontWeight.w900, color: BrandColors.green)),
          Text('Base ${etb(d.basePay)}${d.incentive > 0 ? ' + incentive ${etb(d.incentive)}' : ''}${d.tip > 0 ? ' + tip ${etb(d.tip)}' : ''}', style: const TextStyle(color: BrandColors.inkSoft)),
          const Divider(height: 28),
          _place(Icons.storefront, 'Pickup · ${widget.offer.distanceToStoreKm.toStringAsFixed(1)} km away', d.storeName, d.storeAddress),
          const SizedBox(height: 12),
          _place(Icons.location_on, 'Drop-off · ${d.distanceKm.toStringAsFixed(1)} km trip', d.subcity, d.dropAddress),
          const SizedBox(height: 8),
          Text('${d.itemCount} items · Order #${d.orderNumber}', style: const TextStyle(color: BrandColors.inkSoft)),
          const SizedBox(height: 20),
          Row(children: [
            Expanded(child: OutlinedButton(onPressed: _busy ? null : () => _respond(false), style: OutlinedButton.styleFrom(minimumSize: const Size(0, 54)), child: const Text('Reject'))),
            const SizedBox(width: 12),
            Expanded(flex: 2, child: FilledButton(onPressed: _busy ? null : () => _respond(true), child: const Text('Accept'))),
          ]),
        ]),
      ),
    );
  }

  Widget _place(IconData icon, String label, String title, String sub) => Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Icon(icon, color: BrandColors.green),
        const SizedBox(width: 10),
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(label, style: const TextStyle(color: BrandColors.inkSoft, fontSize: 12)),
            Text(title, style: const TextStyle(fontWeight: FontWeight.w800)),
            if (sub.isNotEmpty) Text(sub, style: const TextStyle(color: BrandColors.inkSoft)),
          ]),
        ),
      ]);
}
