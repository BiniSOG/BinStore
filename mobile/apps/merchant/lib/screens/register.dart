import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:image_picker/image_picker.dart';

import '../state.dart';

/// Store registration with KYC: business license, owner ID and phone are mandatory.
class RegisterScreen extends ConsumerStatefulWidget {
  const RegisterScreen({super.key});

  @override
  ConsumerState<RegisterScreen> createState() => _RegisterScreenState();
}

class _RegisterScreenState extends ConsumerState<RegisterScreen> {
  final _f = <String, TextEditingController>{
    for (final k in ['business_name', 'owner_name', 'phone', 'email', 'business_license_no', 'tin', 'address']) k: TextEditingController(),
  };
  String _subcity = 'Bole';
  double? _lat, _lng;
  final Map<String, String> _docs = {};
  String? _uploading;
  bool _busy = false;
  Map<String, dynamic> _errors = {};

  static const _docTypes = {'business_license': 'Business license *', 'national_id': 'Owner ID (Kebele / national ID) *', 'tin_certificate': 'TIN certificate'};

  @override
  void initState() {
    super.initState();
    final u = ref.read(sessionProvider)?.user;
    _f['phone']!.text = u?.phone ?? '';
    _f['email']!.text = u?.email ?? '';
  }

  @override
  void dispose() {
    for (final c in _f.values) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _locate() async {
    final p = await currentPosition();
    if (!mounted) return;
    if (p == null) {
      showMessage(context, 'Turn on GPS at the store to capture its location', error: true);
      return;
    }
    setState(() {
      _lat = p.latitude;
      _lng = p.longitude;
    });
  }

  Future<void> _upload(String type, ImageSource src) async {
    final file = await ImagePicker().pickImage(source: src, imageQuality: 80, maxWidth: 2000);
    if (file == null) return;
    setState(() => _uploading = type);
    if (mounted) {
      await guard(context, () async {
        final url = await ref.read(apiProvider).upload(file, 'kyc');
        setState(() => _docs[type] = url);
      });
    }
    if (mounted) setState(() => _uploading = null);
  }

  Future<void> _submit() async {
    setState(() {
      _busy = true;
      _errors = {};
    });
    try {
      await ref.read(apiProvider).post<dynamic>('/merchants/register', {
        for (final e in _f.entries) e.key: e.value.text.trim(),
        'subcity': _subcity,
        'lat': _lat ?? 0,
        'lng': _lng ?? 0,
        'documents': [for (final e in _docs.entries) {'doc_type': e.key, 'url': e.value}],
      });
      ref.invalidate(merchantProvider);
      if (mounted && context.canPop()) context.pop();
    } on ApiException catch (e) {
      setState(() => _errors = e.details);
      if (mounted) showMessage(context, e.display, error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _field(String key, String label, {TextInputType? type}) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: TextField(controller: _f[key], keyboardType: type, decoration: InputDecoration(labelText: label, errorText: _errors[key] as String?)),
      );

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Register your store'), actions: [
          TextButton(onPressed: () => ref.read(sessionStoreProvider).clear(), child: const Text('Sign out')),
        ]),
        body: ListView(padding: const EdgeInsets.all(16), children: [
          const Text('Business details', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16)),
          const SizedBox(height: 12),
          _field('business_name', 'Store / business name *'),
          _field('owner_name', 'Owner full name *'),
          _field('phone', 'Phone number *', type: TextInputType.phone),
          _field('email', 'Email', type: TextInputType.emailAddress),
          _field('business_license_no', 'Business license number *'),
          _field('tin', 'TIN'),
          const SizedBox(height: 8),
          const Text('Store location', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16)),
          const SizedBox(height: 12),
          _field('address', 'Street address, landmark *'),
          DropdownButtonFormField<String>(
            initialValue: _subcity,
            decoration: const InputDecoration(labelText: 'Sub city'),
            items: [for (final s in addisSubcities) DropdownMenuItem(value: s, child: Text(s))],
            onChanged: (v) => setState(() => _subcity = v!),
          ),
          const SizedBox(height: 12),
          OutlinedButton.icon(
            onPressed: _locate,
            icon: Icon(_lat == null ? Icons.my_location : Icons.check_circle, color: _lat == null ? null : BrandColors.green),
            label: Text(_lat == null ? 'Capture store GPS location *' : 'Location: ${_lat!.toStringAsFixed(5)}, ${_lng!.toStringAsFixed(5)}'),
          ),
          if (_errors['location'] != null) Text('${_errors['location']}', style: const TextStyle(color: BrandColors.danger)),
          const SizedBox(height: 20),
          const Text('KYC documents', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16)),
          for (final e in _docTypes.entries)
            Card(
              margin: const EdgeInsets.only(top: 10),
              child: ListTile(
                title: Text(e.value),
                subtitle: _errors['documents.${e.key}'] != null
                    ? Text('${_errors['documents.${e.key}']}', style: const TextStyle(color: BrandColors.danger))
                    : Text(_docs.containsKey(e.key) ? 'Uploaded ✓' : 'Photo of the document'),
                trailing: _uploading == e.key
                    ? const SizedBox(width: 24, height: 24, child: CircularProgressIndicator(strokeWidth: 2))
                    : Row(mainAxisSize: MainAxisSize.min, children: [
                        IconButton(onPressed: () => _upload(e.key, ImageSource.camera), icon: const Icon(Icons.photo_camera_outlined)),
                        IconButton(onPressed: () => _upload(e.key, ImageSource.gallery), icon: const Icon(Icons.photo_library_outlined)),
                      ]),
              ),
            ),
          const SizedBox(height: 24),
          FilledButton(onPressed: _busy ? null : _submit, child: const Text('Submit for approval')),
          const SizedBox(height: 24),
        ]),
      );
}
