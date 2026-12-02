import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:go_router/go_router.dart';

const _storage = FlutterSecureStorage();
const _phoneKey = 'binstore.driver.phone';

/// Daily login with phone + PIN (after OTP onboarding).
class PinLoginScreen extends ConsumerStatefulWidget {
  const PinLoginScreen({super.key});

  @override
  ConsumerState<PinLoginScreen> createState() => _PinLoginScreenState();
}

class _PinLoginScreenState extends ConsumerState<PinLoginScreen> {
  final _phone = TextEditingController();
  final _pin = TextEditingController();
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _storage.read(key: _phoneKey).then((v) {
      if (v != null && mounted) setState(() => _phone.text = v);
    }).catchError((Object _) {}); // keystore unavailable: user types the number
  }

  Future<void> _login() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/auth/pin/login', {'phone': _phone.text.trim(), 'pin': _pin.text});
      await _storage.write(key: _phoneKey, value: _phone.text.trim());
      await ref.read(sessionStoreProvider).save(Session.fromJson(r));
    } on ApiException catch (e) {
      setState(() => _error = e.code == 'onboarding_required' ? 'This number is not registered yet. Tap "New partner" to sign up.' : e.display);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        backgroundColor: Colors.white,
        body: SafeArea(
          child: ListView(padding: const EdgeInsets.all(24), children: [
            const BrandHeader(tagline: 'Delivery Partner'),
            const SizedBox(height: 40),
            const Text('Welcome back', style: TextStyle(fontSize: 26, fontWeight: FontWeight.w800)),
            const Text('Log in with your phone number and PIN.', style: TextStyle(color: BrandColors.inkSoft)),
            const SizedBox(height: 24),
            TextField(controller: _phone, keyboardType: TextInputType.phone, decoration: const InputDecoration(labelText: 'Phone number', prefixIcon: Icon(Icons.phone))),
            const SizedBox(height: 16),
            TextField(
              controller: _pin,
              obscureText: true,
              keyboardType: TextInputType.number,
              maxLength: 6,
              inputFormatters: [FilteringTextInputFormatter.digitsOnly],
              decoration: const InputDecoration(labelText: 'PIN', prefixIcon: Icon(Icons.lock_outline), counterText: ''),
              onSubmitted: (_) => _login(),
            ),
            if (_error != null) Padding(padding: const EdgeInsets.only(top: 12), child: Text(_error!, style: const TextStyle(color: BrandColors.danger, fontWeight: FontWeight.w600))),
            const SizedBox(height: 24),
            FilledButton(onPressed: _busy ? null : _login, child: const Text('Log in')),
            const SizedBox(height: 12),
            OutlinedButton(onPressed: () => context.go('/signup'), child: const Text('New partner? Sign up')),
            TextButton(onPressed: () => context.go('/signup'), child: const Text('Forgot PIN? Reset with OTP')),
          ]),
        ),
      );
}

/// After OTP verification the partner chooses a 4-digit PIN.
class SetPinScreen extends ConsumerStatefulWidget {
  const SetPinScreen({super.key, required this.setupToken});

  final String setupToken;

  @override
  ConsumerState<SetPinScreen> createState() => _SetPinScreenState();
}

class _SetPinScreenState extends ConsumerState<SetPinScreen> {
  final _pin = TextEditingController();
  final _confirm = TextEditingController();
  bool _busy = false;
  String? _error;

  Future<void> _save() async {
    if (_pin.text.length != 4) return setState(() => _error = 'PIN must be 4 digits');
    if (_pin.text != _confirm.text) return setState(() => _error = 'PINs do not match');
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/auth/pin/set', {'setup_token': widget.setupToken, 'pin': _pin.text});
      final s = Session.fromJson(r);
      await _storage.write(key: _phoneKey, value: s.user.phone);
      await ref.read(sessionStoreProvider).save(s);
    } catch (e) {
      setState(() => _error = errorMessage(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    InputDecoration deco(String l) => InputDecoration(labelText: l, counterText: '', prefixIcon: const Icon(Icons.pin_outlined));
    return Scaffold(
      appBar: AppBar(title: const Text('Create your PIN')),
      body: ListView(padding: const EdgeInsets.all(24), children: [
        const Text('You will use this PIN to log in every day.', style: TextStyle(color: BrandColors.inkSoft)),
        const SizedBox(height: 20),
        TextField(controller: _pin, obscureText: true, maxLength: 4, keyboardType: TextInputType.number, inputFormatters: [FilteringTextInputFormatter.digitsOnly], decoration: deco('4-digit PIN')),
        const SizedBox(height: 12),
        TextField(controller: _confirm, obscureText: true, maxLength: 4, keyboardType: TextInputType.number, inputFormatters: [FilteringTextInputFormatter.digitsOnly], decoration: deco('Confirm PIN')),
        if (_error != null) Padding(padding: const EdgeInsets.only(top: 12), child: Text(_error!, style: const TextStyle(color: BrandColors.danger))),
        const SizedBox(height: 24),
        FilledButton(onPressed: _busy ? null : _save, child: const Text('Save PIN & continue')),
      ]),
    );
  }
}
