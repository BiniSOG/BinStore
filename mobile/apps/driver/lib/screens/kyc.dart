import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import '../state.dart';

/// Mandatory KYC before the first delivery.
class KycScreen extends ConsumerStatefulWidget {
  const KycScreen({super.key, required this.driver});

  final Map<String, dynamic> driver;

  @override
  ConsumerState<KycScreen> createState() => _KycScreenState();
}

class _KycScreenState extends ConsumerState<KycScreen> {
  late final _name = TextEditingController(text: '${widget.driver['name'] ?? ''}');
  late final _plate = TextEditingController(text: '${widget.driver['vehicle_plate'] ?? ''}');
  String _vehicle = 'motorbike';
  final Map<String, String> _docs = {};
  String? _uploading;
  bool _busy = false;
  Map<String, dynamic> _errors = {};

  bool get _motorised => _vehicle == 'motorbike' || _vehicle == 'car';

  Map<String, String> get _required => {
        'national_id': 'National ID / Kebele ID',
        if (_motorised) 'driving_license': 'Driving license',
        if (_motorised) 'vehicle_registration': 'Vehicle registration (libre) — optional',
        'selfie': 'Selfie',
      };

  Future<void> _capture(String type) async {
    final file = await ImagePicker().pickImage(
      source: ImageSource.camera,
      preferredCameraDevice: type == 'selfie' ? CameraDevice.front : CameraDevice.rear,
      imageQuality: 80,
      maxWidth: 2000,
    );
    if (file == null || !mounted) return;
    setState(() => _uploading = type);
    await guard(context, () async {
      final url = await ref.read(apiProvider).upload(file, 'kyc');
      setState(() => _docs[type] = url);
    });
    if (mounted) setState(() => _uploading = null);
  }

  Future<void> _submit() async {
    setState(() {
      _busy = true;
      _errors = {};
    });
    try {
      await ref.read(apiProvider).post<dynamic>('/drivers/me/kyc', {
        'name': _name.text.trim(),
        'vehicle_type': _vehicle,
        'vehicle_plate': _plate.text.trim(),
        'documents': [for (final e in _docs.entries) {'doc_type': e.key, 'url': e.value}],
      });
      ref.invalidate(driverProvider);
    } on ApiException catch (e) {
      setState(() => _errors = e.details);
      if (mounted) showMessage(context, e.display, error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final rejected = widget.driver['kyc_status'] == 'rejected';
    return Scaffold(
      appBar: AppBar(title: const Text('Complete your KYC'), actions: [
        TextButton(onPressed: () => ref.read(sessionStoreProvider).clear(), child: const Text('Log out')),
      ]),
      body: ListView(padding: const EdgeInsets.all(16), children: [
        if (rejected)
          Card(
            color: const Color(0xFFFDECEA),
            child: ListTile(leading: const Icon(Icons.error_outline, color: BrandColors.danger), title: const Text('Please fix your KYC'), subtitle: Text('${widget.driver['kyc_reason']}')),
          ),
        const Text('Verification is required before your first delivery.', style: TextStyle(color: BrandColors.inkSoft)),
        const SizedBox(height: 16),
        TextField(controller: _name, textCapitalization: TextCapitalization.words, decoration: InputDecoration(labelText: 'Full name (as on ID)', errorText: _errors['name'] as String?)),
        const SizedBox(height: 16),
        const Text('Vehicle', style: TextStyle(fontWeight: FontWeight.w700)),
        const SizedBox(height: 8),
        Wrap(spacing: 8, children: [
          for (final v in const [('motorbike', 'Motorbike', Icons.two_wheeler), ('bicycle', 'Bicycle', Icons.pedal_bike), ('car', 'Car', Icons.directions_car), ('on_foot', 'On foot', Icons.directions_walk)])
            ChoiceChip(avatar: Icon(v.$3, size: 18), label: Text(v.$2), selected: _vehicle == v.$1, onSelected: (_) => setState(() => _vehicle = v.$1)),
        ]),
        if (_motorised) ...[
          const SizedBox(height: 12),
          TextField(controller: _plate, textCapitalization: TextCapitalization.characters, decoration: InputDecoration(labelText: 'Plate number', errorText: _errors['vehicle_plate'] as String?)),
        ],
        const SizedBox(height: 20),
        const Text('Documents', style: TextStyle(fontWeight: FontWeight.w700)),
        for (final e in _required.entries)
          Card(
            margin: const EdgeInsets.only(top: 10),
            child: ListTile(
              leading: Icon(_docs.containsKey(e.key) ? Icons.check_circle : Icons.badge_outlined, color: _docs.containsKey(e.key) ? BrandColors.green : BrandColors.inkFaint),
              title: Text(e.value),
              subtitle: _errors['documents.${e.key}'] != null ? Text('${_errors['documents.${e.key}']}', style: const TextStyle(color: BrandColors.danger)) : null,
              trailing: _uploading == e.key
                  ? const SizedBox(width: 24, height: 24, child: CircularProgressIndicator(strokeWidth: 2))
                  : TextButton.icon(onPressed: () => _capture(e.key), icon: const Icon(Icons.photo_camera_outlined), label: Text(_docs.containsKey(e.key) ? 'Retake' : 'Capture')),
            ),
          ),
        const SizedBox(height: 24),
        FilledButton(onPressed: _busy ? null : _submit, child: const Text('Submit for verification')),
      ]),
    );
  }
}

class KycPendingScreen extends ConsumerWidget {
  const KycPendingScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) => Scaffold(
        body: SafeArea(
          child: RefreshIndicator(
            onRefresh: () async => ref.invalidate(driverProvider),
            child: ListView(padding: const EdgeInsets.all(24), children: [
              const SizedBox(height: 80),
              const Icon(Icons.verified_user_outlined, size: 84, color: BrandColors.warning),
              const SizedBox(height: 16),
              const Text('KYC under review', textAlign: TextAlign.center, style: TextStyle(fontSize: 24, fontWeight: FontWeight.w800)),
              const SizedBox(height: 8),
              const Text('We will notify you as soon as your documents are approved. Pull down to refresh.', textAlign: TextAlign.center, style: TextStyle(color: BrandColors.inkSoft)),
              const SizedBox(height: 24),
              TextButton(onPressed: () => ref.read(sessionStoreProvider).clear(), child: const Text('Log out')),
            ]),
          ),
        ),
      );
}
