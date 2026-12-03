import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:google_maps_flutter/google_maps_flutter.dart';

import '../state.dart';
import '../ui/style.dart';

/// Add/edit a delivery address. GPS auto-detects the location (10–20 m
/// accuracy on most phones); with GPS off the user drags the map pin and types
/// the address manually.
class AddressFormScreen extends ConsumerStatefulWidget {
  const AddressFormScreen({super.key, this.existing, this.firstTime = false});

  final Address? existing;
  final bool firstTime;

  @override
  ConsumerState<AddressFormScreen> createState() => _AddressFormScreenState();
}

class _AddressFormScreenState extends ConsumerState<AddressFormScreen> {
  static const _addis = LatLng(9.0108, 38.7613);
  late final _line1 = TextEditingController(text: widget.existing?.line1);
  late final _line2 = TextEditingController(text: widget.existing?.line2);
  late String _label = widget.existing?.label ?? 'Home';
  late String _subcity = widget.existing?.subcity.isNotEmpty == true ? widget.existing!.subcity : 'Bole';
  late LatLng _pin = widget.existing != null ? LatLng(widget.existing!.lat, widget.existing!.lng) : _addis;
  late String _source = widget.existing?.source ?? 'manual';
  double? _accuracy;
  bool _locating = false;
  bool _saving = false;
  GoogleMapController? _map;

  @override
  void initState() {
    super.initState();
    if (widget.existing == null) WidgetsBinding.instance.addPostFrameCallback((_) => _detect());
  }

  @override
  void dispose() {
    _line1.dispose();
    _line2.dispose();
    super.dispose();
  }

  Future<void> _detect() async {
    setState(() => _locating = true);
    final pos = await currentPosition();
    if (!mounted) return;
    setState(() => _locating = false);
    if (pos == null) {
      showMessage(context, 'GPS is off — move the pin to your location and enter the address manually.');
      setState(() => _source = 'manual');
      return;
    }
    setState(() {
      _pin = LatLng(pos.latitude, pos.longitude);
      _accuracy = pos.accuracy;
      _source = 'gps';
    });
    _map?.animateCamera(CameraUpdate.newLatLngZoom(_pin, 17));
  }

  Future<void> _save() async {
    if (_line1.text.trim().isEmpty) {
      showMessage(context, 'Enter your house / building and street', error: true);
      return;
    }
    setState(() => _saving = true);
    final body = Address(
      label: _label,
      line1: _line1.text.trim(),
      line2: _line2.text.trim(),
      subcity: _subcity,
      lat: _pin.latitude,
      lng: _pin.longitude,
      source: _source,
      isDefault: widget.existing?.isDefault ?? widget.firstTime,
    ).toJson();
    final ok = await guard(context, () async {
      final api = ref.read(apiProvider);
      final r = widget.existing == null
          ? await api.post<Map<String, dynamic>>('/users/me/addresses', body)
          : await api.put<Map<String, dynamic>>('/users/me/addresses/${widget.existing!.id}', body);
      ref.read(selectedAddressIdProvider.notifier).select('${r['id']}');
    });
    if (!mounted) return;
    setState(() => _saving = false);
    if (ok) {
      ref.invalidate(addressesProvider);
      context.pop();
    }
  }

  @override
  Widget build(BuildContext context) {
    return LavScaffold(
      appBar: AppBar(title: Text(widget.existing == null ? 'Add delivery address' : 'Edit address')),
      body: ListView(children: [
        SizedBox(
          height: 280,
          child: Stack(children: [
            GoogleMap(
              initialCameraPosition: CameraPosition(target: _pin, zoom: 16),
              onMapCreated: (c) => _map = c,
              onCameraMove: (p) => _pin = p.target,
              onCameraIdle: () => setState(() {}),
              myLocationEnabled: _source == 'gps',
              myLocationButtonEnabled: false,
              zoomControlsEnabled: false,
            ),
            const Center(child: Padding(padding: EdgeInsets.only(bottom: 36), child: Icon(Icons.location_on, size: 44, color: BrandColors.danger))),
            Positioned(
              right: 12,
              bottom: 12,
              child: FloatingActionButton.small(
                heroTag: 'gps',
                onPressed: _locating ? null : _detect,
                child: _locating ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2)) : const Icon(Icons.my_location),
              ),
            ),
          ]),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
          child: Text(
            _source == 'gps' ? 'Located by GPS${_accuracy != null ? ' (±${_accuracy!.round()} m)' : ''}. Drag the map to adjust.' : 'Drag the map so the pin marks your door.',
            style: const TextStyle(color: Lav.inkSoft, fontSize: 12),
          ),
        ),
        Padding(
          padding: const EdgeInsets.all(16),
          child: Column(children: [
            TextField(controller: _line1, decoration: const InputDecoration(labelText: 'House / building, street *')),
            const SizedBox(height: 12),
            TextField(controller: _line2, decoration: const InputDecoration(labelText: 'Landmark, floor, apartment (optional)')),
            const SizedBox(height: 12),
            DropdownButtonFormField<String>(
              initialValue: addisSubcities.contains(_subcity) ? _subcity : null,
              decoration: const InputDecoration(labelText: 'Sub city'),
              items: [for (final s in addisSubcities) DropdownMenuItem(value: s, child: Text(s))],
              onChanged: (v) => setState(() => _subcity = v!),
            ),
            const SizedBox(height: 12),
            Row(children: [
              for (final l in ['Home', 'Work', 'Other'])
                Padding(padding: const EdgeInsets.only(right: 8), child: ChoiceChip(label: Text(l), selected: _label == l, onSelected: (_) => setState(() => _label = l))),
            ]),
            const SizedBox(height: 20),
            FilledButton(onPressed: _saving ? null : _save, child: const Text('Save address')),
          ]),
        ),
      ]),
    );
  }
}
