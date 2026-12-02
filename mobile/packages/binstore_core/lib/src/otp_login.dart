import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'api.dart';
import 'session.dart';
import 'theme.dart';
import 'widgets.dart';

/// Result of verifying an OTP. Drivers get a PIN-setup token instead of a session.
class OtpResult {
  OtpResult({this.session, this.setupToken});

  final Session? session;
  final String? setupToken;
}

/// Phone (or email) + OTP sign-in used by all three apps.
///
/// Customers and merchants are signed in directly. For delivery partners the
/// server returns a `setup_token`, passed to [onPinSetup].
class OtpLoginScreen extends ConsumerStatefulWidget {
  const OtpLoginScreen({
    super.key,
    required this.role,
    required this.title,
    required this.subtitle,
    this.allowEmail = true,
    this.onPinSetup,
    this.footer,
    this.header,
  });

  final String role;
  final String title;
  final String subtitle;
  final bool allowEmail;
  final void Function(String setupToken)? onPinSetup;
  final Widget? footer;
  final Widget? header;

  @override
  ConsumerState<OtpLoginScreen> createState() => _OtpLoginScreenState();
}

class _OtpLoginScreenState extends ConsumerState<OtpLoginScreen> {
  final _dest = TextEditingController();
  final _code = TextEditingController();
  final _name = TextEditingController();
  String _channel = 'sms';
  bool _sent = false;
  bool _busy = false;
  String? _devCode;
  String? _error;
  int _cooldown = 0;
  Timer? _timer;

  @override
  void dispose() {
    _timer?.cancel();
    _dest.dispose();
    _code.dispose();
    _name.dispose();
    super.dispose();
  }

  Future<void> _request() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/auth/otp/request', {
        'channel': _channel,
        'destination': _dest.text.trim(),
        'role': widget.role,
      });
      setState(() {
        _sent = true;
        _devCode = r['dev_code'] as String?;
        _cooldown = (r['resend_after'] as num?)?.toInt() ?? 30;
      });
      _timer?.cancel();
      _timer = Timer.periodic(const Duration(seconds: 1), (t) {
        if (_cooldown <= 1) t.cancel();
        if (mounted) setState(() => _cooldown--);
      });
    } catch (e) {
      setState(() => _error = errorMessage(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _verify() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/auth/otp/verify', {
        'channel': _channel,
        'destination': _dest.text.trim(),
        'role': widget.role,
        'code': _code.text.trim(),
        'name': _name.text.trim(),
      });
      if (r['pin_setup_required'] == true) {
        widget.onPinSetup?.call(r['setup_token'] as String);
      } else {
        await ref.read(sessionStoreProvider).save(Session.fromJson(r));
      }
    } catch (e) {
      setState(() => _error = errorMessage(e)); // e.g. “Invalid OTP.”
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final isPhone = _channel == 'sms';
    return Scaffold(
      backgroundColor: Colors.white,
      body: SafeArea(
        child: ListView(padding: const EdgeInsets.all(24), children: [
          if (widget.header != null) widget.header!,
          const SizedBox(height: 24),
          Text(widget.title, style: const TextStyle(fontSize: 26, fontWeight: FontWeight.w800)),
          const SizedBox(height: 6),
          Text(widget.subtitle, style: const TextStyle(color: BrandColors.inkSoft)),
          const SizedBox(height: 24),
          if (widget.allowEmail && !_sent)
            SegmentedButton<String>(
              segments: const [
                ButtonSegment(value: 'sms', label: Text('Phone'), icon: Icon(Icons.phone_iphone)),
                ButtonSegment(value: 'email', label: Text('Email'), icon: Icon(Icons.alternate_email)),
              ],
              selected: {_channel},
              onSelectionChanged: (v) => setState(() {
                _channel = v.first;
                _dest.clear();
              }),
            ),
          const SizedBox(height: 16),
          TextField(
            controller: _dest,
            enabled: !_sent,
            keyboardType: isPhone ? TextInputType.phone : TextInputType.emailAddress,
            decoration: InputDecoration(
              labelText: isPhone ? 'Phone number' : 'Email address',
              hintText: isPhone ? '09XX XXX XXX' : 'you@example.com',
              prefixIcon: Icon(isPhone ? Icons.phone : Icons.email_outlined),
            ),
          ),
          if (_sent) ...[
            const SizedBox(height: 16),
            TextField(
              controller: _code,
              autofocus: true,
              keyboardType: TextInputType.number,
              maxLength: 6,
              inputFormatters: [FilteringTextInputFormatter.digitsOnly],
              style: const TextStyle(fontSize: 22, letterSpacing: 8, fontWeight: FontWeight.w700),
              decoration: InputDecoration(labelText: 'Verification code', counterText: '', helperText: _devCode != null ? 'Development code: $_devCode' : 'Sent to ${_dest.text}'),
            ),
            if (widget.role == 'customer') ...[
              const SizedBox(height: 12),
              TextField(controller: _name, textCapitalization: TextCapitalization.words, decoration: const InputDecoration(labelText: 'Your name (for new accounts)')),
            ],
          ],
          if (_error != null) Padding(padding: const EdgeInsets.only(top: 12), child: Text(_error!, style: const TextStyle(color: BrandColors.danger, fontWeight: FontWeight.w600))),
          const SizedBox(height: 24),
          FilledButton(
            onPressed: _busy ? null : (_sent ? _verify : _request),
            child: _busy ? const SizedBox(width: 22, height: 22, child: CircularProgressIndicator(strokeWidth: 2.5, color: Colors.white)) : Text(_sent ? 'Verify' : 'Send code'),
          ),
          if (_sent)
            TextButton(
              onPressed: _cooldown > 0 || _busy ? null : _request,
              child: Text(_cooldown > 0 ? 'Resend code in ${_cooldown}s' : 'Resend code'),
            ),
          if (_sent)
            TextButton(
              onPressed: () => setState(() {
                _sent = false;
                _code.clear();
                _error = null;
              }),
              child: const Text('Change number'),
            ),
          if (widget.footer != null) widget.footer!,
        ]),
      ),
    );
  }
}

/// Brand mark used on sign-in screens.
class BrandHeader extends StatelessWidget {
  const BrandHeader({super.key, required this.tagline});

  final String tagline;

  @override
  Widget build(BuildContext context) => Row(children: [
        Container(
          width: 44,
          height: 44,
          decoration: BoxDecoration(color: BrandColors.yellow, borderRadius: BorderRadius.circular(12)),
          child: const Icon(Icons.shopping_bag_rounded, color: BrandColors.green),
        ),
        const SizedBox(width: 12),
        Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          const Text.rich(TextSpan(children: [
            TextSpan(text: 'Bin', style: TextStyle(fontSize: 22, fontWeight: FontWeight.w900)),
            TextSpan(text: 'Store', style: TextStyle(fontSize: 22, fontWeight: FontWeight.w900, color: BrandColors.green)),
          ])),
          Text(tagline, style: const TextStyle(color: BrandColors.inkSoft, fontSize: 12)),
        ]),
      ]);
}
