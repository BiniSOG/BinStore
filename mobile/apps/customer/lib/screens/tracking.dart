import 'dart:async';

import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:google_maps_flutter/google_maps_flutter.dart';

import '../state.dart';

const _steps = ['confirmed', 'packed', 'driver_assigned', 'on_the_way', 'delivered'];
const _stepLabels = ['Confirmed', 'Packed', 'Driver Assigned', 'On The Way', 'Delivered'];

/// Live order tracking: status, map with the rider's position (refreshed every
/// 15 s and pushed in realtime), ETA, delivery code and masked calling.
class TrackingScreen extends ConsumerStatefulWidget {
  const TrackingScreen({super.key, required this.orderId});

  final String orderId;

  @override
  ConsumerState<TrackingScreen> createState() => _TrackingScreenState();
}

class _TrackingScreenState extends ConsumerState<TrackingScreen> {
  Timer? _timer;
  LatLng? _driver;
  int? _eta;
  String _driverVehicle = '';
  GoogleMapController? _map;
  StreamSubscription<RealtimeMessage>? _rt;

  @override
  void initState() {
    super.initState();
    _loadTracking();
    _timer = Timer.periodic(const Duration(seconds: 15), (_) {
      ref.invalidate(orderProvider(widget.orderId));
      _loadTracking();
    });
    _rt = ref.read(realtimeProvider).stream.listen((m) {
      if (m.type == 'driver.location' && m.data['order_id'] == widget.orderId) {
        setState(() {
          _driver = LatLng((m.data['lat'] as num).toDouble(), (m.data['lng'] as num).toDouble());
          _eta = (m.data['eta_minutes'] as num?)?.toInt();
        });
        _map?.animateCamera(CameraUpdate.newLatLng(_driver!));
      }
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    _rt?.cancel();
    super.dispose();
  }

  Future<void> _loadTracking() async {
    try {
      final t = await ref.read(apiProvider).get<Map<String, dynamic>>('/deliveries/order/${widget.orderId}/tracking');
      final d = t['driver'] as Map?;
      if (!mounted) return;
      setState(() {
        _eta = (t['eta_minutes'] as num?)?.toInt() ?? _eta;
        if (d != null && d['lat'] != null) _driver = LatLng((d['lat'] as num).toDouble(), (d['lng'] as num).toDouble());
        if (d != null) _driverVehicle = '${d['vehicle_type']} ${d['plate'] ?? ''}'.trim();
      });
    } catch (_) {}
  }

  Future<void> _callDriver() async {
    await guard(context, () async {
      final r = await ref.read(apiProvider).get<Map<String, dynamic>>('/deliveries/order/${widget.orderId}/contact');
      await dial(r['dial'] as String); // masked number + session PIN
    });
  }

  @override
  Widget build(BuildContext context) {
    final order = ref.watch(orderProvider(widget.orderId));
    return Scaffold(
      appBar: AppBar(title: Text(order.value == null ? 'Track order' : 'Order #${order.value!.number}'), actions: [
        TextButton(onPressed: () => context.push('/orders/${widget.orderId}'), child: const Text('Details')),
      ]),
      body: AsyncView(
        value: order,
        onRetry: () => ref.invalidate(orderProvider(widget.orderId)),
        builder: (o) => ListView(children: [
          SizedBox(height: 260, child: _mapFor(o)),
          _Header(order: o, eta: _eta),
          if (o.status == 'placed')
            const Padding(
              padding: EdgeInsets.symmetric(horizontal: 16),
              child: Text('Waiting for the store to confirm your order…', style: TextStyle(color: BrandColors.inkSoft)),
            ),
          if (const ['cancelled', 'rejected'].contains(o.status))
            Padding(
              padding: const EdgeInsets.all(16),
              child: Card(
                color: const Color(0xFFFDECEA),
                child: ListTile(
                  leading: const Icon(Icons.info_outline, color: BrandColors.danger),
                  title: Text(o.status == 'rejected' ? 'The store could not accept your order' : 'Order cancelled'),
                  subtitle: Text([if (o.reason.isNotEmpty) o.reason, if (o.paymentStatus.contains('refund') || o.paymentStatus == 'paid') 'Your refund is being processed.'].join('\n')),
                ),
              ),
            )
          else
            _Stepper(status: o.status),
          if (o.status == 'on_the_way' || o.status == 'driver_assigned')
            Card(
              margin: const EdgeInsets.all(12),
              color: BrandColors.greenSoft,
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Row(children: [
                  const Icon(Icons.lock_outline, color: BrandColors.green),
                  const SizedBox(width: 12),
                  const Expanded(child: Text('Share this code with your delivery partner', style: TextStyle(fontWeight: FontWeight.w600))),
                  Text(o.deliveryOtp, style: const TextStyle(fontSize: 26, fontWeight: FontWeight.w900, letterSpacing: 4, color: BrandColors.green)),
                ]),
              ),
            ),
          if (o.driverName.isNotEmpty && o.isActive)
            Card(
              margin: const EdgeInsets.symmetric(horizontal: 12),
              child: ListTile(
                leading: const CircleAvatar(backgroundColor: BrandColors.yellow, child: Icon(Icons.delivery_dining, color: BrandColors.ink)),
                title: Text(o.driverName, style: const TextStyle(fontWeight: FontWeight.w700)),
                subtitle: Text(_driverVehicle.isNotEmpty ? _driverVehicle : o.driverVehicle),
                trailing: FilledButton.icon(
                  style: FilledButton.styleFrom(minimumSize: const Size(0, 40)),
                  onPressed: _callDriver,
                  icon: const Icon(Icons.call, size: 18),
                  label: const Text('Call'),
                ),
              ),
            ),
          const SizedBox(height: 12),
          if (o.status == 'on_the_way')
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: OutlinedButton.icon(
                icon: const Icon(Icons.inventory_outlined),
                label: const Text('I received my order'),
                onPressed: () async {
                  final ok = await guard(context, () => ref.read(apiProvider).post<dynamic>('/orders/${o.id}/received'), success: 'Enjoy your order!');
                  if (ok) ref.invalidate(orderProvider(o.id));
                },
              ),
            ),
          if (o.status == 'delivered')
            Padding(
              padding: const EdgeInsets.all(12),
              child: FilledButton(onPressed: () => context.push('/orders/${o.id}'), child: Text(o.rating == null ? 'Rate your order' : 'View order')),
            ),
          if (o.status == 'placed')
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: TextButton(
                onPressed: () async {
                  final ok = await guard(context, () => ref.read(apiProvider).post<dynamic>('/orders/${o.id}/cancel', {'reason': 'Changed my mind'}), success: 'Order cancelled. Refund on its way.');
                  if (ok) ref.invalidate(orderProvider(o.id));
                },
                child: const Text('Cancel order', style: TextStyle(color: BrandColors.danger)),
              ),
            ),
          const SizedBox(height: 32),
        ]),
      ),
    );
  }

  Widget _mapFor(Order o) {
    final store = LatLng(o.storeLat, o.storeLng);
    final drop = LatLng(o.dropLat, o.dropLng);
    final markers = <Marker>{
      Marker(markerId: const MarkerId('store'), position: store, infoWindow: InfoWindow(title: o.storeName), icon: BitmapDescriptor.defaultMarkerWithHue(BitmapDescriptor.hueGreen)),
      Marker(markerId: const MarkerId('drop'), position: drop, infoWindow: const InfoWindow(title: 'You'), icon: BitmapDescriptor.defaultMarkerWithHue(BitmapDescriptor.hueRed)),
      if (_driver != null && o.isActive)
        Marker(markerId: const MarkerId('driver'), position: _driver!, infoWindow: InfoWindow(title: o.driverName), icon: BitmapDescriptor.defaultMarkerWithHue(BitmapDescriptor.hueYellow)),
    };
    return GoogleMap(
      initialCameraPosition: CameraPosition(target: LatLng((o.storeLat + o.dropLat) / 2, (o.storeLng + o.dropLng) / 2), zoom: 14),
      markers: markers,
      polylines: {
        Polyline(polylineId: const PolylineId('route'), points: [store, if (_driver != null && o.status == 'on_the_way') _driver!, drop], color: BrandColors.green, width: 4),
      },
      myLocationButtonEnabled: false,
      zoomControlsEnabled: false,
      onMapCreated: (c) => _map = c,
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.order, required this.eta});

  final Order order;
  final int? eta;

  @override
  Widget build(BuildContext context) {
    final active = order.isActive && order.status != 'pending_payment';
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 8),
      child: Row(children: [
        Expanded(
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(orderStatusLabels[order.status] ?? order.status, style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w900)),
            Text(order.storeName, style: const TextStyle(color: BrandColors.inkSoft)),
          ]),
        ),
        if (active)
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
            decoration: BoxDecoration(color: BrandColors.green, borderRadius: BorderRadius.circular(12)),
            child: Column(children: [
              Text('${eta ?? order.etaMinutes}', style: const TextStyle(color: Colors.white, fontSize: 22, fontWeight: FontWeight.w900)),
              const Text('min', style: TextStyle(color: Colors.white70, fontSize: 12)),
            ]),
          ),
        if (order.status == 'delivered') StatusChip('delivered', label: 'Delivered ${timeOnly(order.deliveredAt)}'),
      ]),
    );
  }
}

class _Stepper extends StatelessWidget {
  const _Stepper({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final idx = _steps.indexOf(status);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      child: Column(children: [
        for (var i = 0; i < _steps.length; i++)
          Row(children: [
            Column(children: [
              Icon(i <= idx ? Icons.check_circle : Icons.radio_button_unchecked, color: i <= idx ? BrandColors.green : BrandColors.line, size: 22),
              if (i < _steps.length - 1) Container(width: 2, height: 20, color: i < idx ? BrandColors.green : BrandColors.line),
            ]),
            const SizedBox(width: 12),
            Padding(
              padding: const EdgeInsets.only(bottom: 20),
              child: Text(_stepLabels[i], style: TextStyle(fontWeight: i == idx ? FontWeight.w800 : FontWeight.w500, color: i <= idx ? BrandColors.ink : BrandColors.inkFaint)),
            ),
          ]),
      ]),
    );
  }
}
