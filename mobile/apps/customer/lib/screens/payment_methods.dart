import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../ui/style.dart';

final _methodsProvider = FutureProvider.autoDispose<List<Map<String, dynamic>>>((ref) async {
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/payment-methods');
  return list.map((e) => Map<String, dynamic>.from(e as Map)).toList();
});

/// Saved payment methods. New methods are activated only after OTP
/// authentication; the server stores a gateway token and the last 4 digits.
class PaymentMethodsScreen extends ConsumerWidget {
  const PaymentMethodsScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final list = ref.watch(_methodsProvider);
    return LavScaffold(
      appBar: AppBar(title: const Text('Payment methods')),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () async {
          final added = await showModalBottomSheet<bool>(context: context, isScrollControlled: true, showDragHandle: true, builder: (_) => const _AddMethodSheet());
          if (added == true) ref.invalidate(_methodsProvider);
        },
        icon: const Icon(Icons.add),
        label: const Text('Add method'),
      ),
      body: AsyncView(
        value: list,
        onRetry: () => ref.invalidate(_methodsProvider),
        builder: (items) => items.isEmpty
            ? const EmptyState(icon: Icons.account_balance_wallet_outlined, title: 'No saved methods', subtitle: 'Save TeleBirr, Chapa or ArifPay for faster checkout.')
            : ListView(padding: const EdgeInsets.all(12), children: [
                for (final m in items)
                  Card(
                    margin: const EdgeInsets.only(bottom: 10),
                    child: ListTile(
                      leading: Icon(m['kind'] == 'card' ? Icons.credit_card : Icons.phone_android, color: Lav.primary),
                      title: Text('${humanize('${m['brand']}')} •••• ${m['last4']}', style: const TextStyle(fontWeight: FontWeight.w700)),
                      subtitle: Text('${humanize('${m['provider']}')}${m['is_default'] == true ? ' · Default' : ''}'),
                      trailing: PopupMenuButton<String>(
                        onSelected: (v) async {
                          final api = ref.read(apiProvider);
                          await guard(context, () => v == 'default' ? api.post<dynamic>('/payment-methods/${m['id']}/default') : api.delete<dynamic>('/payment-methods/${m['id']}'));
                          ref.invalidate(_methodsProvider);
                        },
                        itemBuilder: (_) => const [PopupMenuItem(value: 'default', child: Text('Make default')), PopupMenuItem(value: 'delete', child: Text('Remove'))],
                      ),
                    ),
                  ),
              ]),
      ),
    );
  }
}

class _AddMethodSheet extends ConsumerStatefulWidget {
  const _AddMethodSheet();

  @override
  ConsumerState<_AddMethodSheet> createState() => _AddMethodSheetState();
}

class _AddMethodSheetState extends ConsumerState<_AddMethodSheet> {
  String _provider = 'telebirr';
  String _kind = 'wallet';
  final _account = TextEditingController();
  final _otp = TextEditingController();
  String? _pendingId;
  String? _devCode;
  bool _busy = false;

  @override
  void dispose() {
    _account.dispose();
    _otp.dispose();
    super.dispose();
  }

  Future<void> _start() async {
    setState(() => _busy = true);
    await guard(context, () async {
      final r = await ref.read(apiProvider).post<Map<String, dynamic>>('/payment-methods', {'provider': _provider, 'kind': _kind, 'account': _account.text});
      setState(() {
        _pendingId = (r['method'] as Map)['id'] as String;
        _devCode = r['dev_code'] as String?;
      });
    });
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _verify() async {
    setState(() => _busy = true);
    final ok = await guard(context, () => ref.read(apiProvider).post<dynamic>('/payment-methods/$_pendingId/verify', {'code': _otp.text.trim()}), success: 'Payment method saved securely');
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) Navigator.pop(context, true);
  }

  @override
  Widget build(BuildContext context) => Padding(
        padding: EdgeInsets.fromLTRB(16, 0, 16, MediaQuery.viewInsetsOf(context).bottom + 16),
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          const Text('Add payment method', style: TextStyle(fontSize: 20, fontWeight: FontWeight.w800)),
          const SizedBox(height: 12),
          if (_pendingId == null) ...[
            SegmentedButton<String>(
              segments: const [ButtonSegment(value: 'telebirr', label: Text('TeleBirr')), ButtonSegment(value: 'chapa', label: Text('Chapa')), ButtonSegment(value: 'arifpay', label: Text('ArifPay'))],
              selected: {_provider},
              onSelectionChanged: (v) => setState(() {
                _provider = v.first;
                if (_provider == 'telebirr') _kind = 'wallet';
              }),
            ),
            if (_provider != 'telebirr') ...[
              const SizedBox(height: 8),
              SegmentedButton<String>(
                segments: const [ButtonSegment(value: 'wallet', label: Text('Mobile wallet')), ButtonSegment(value: 'card', label: Text('Card'))],
                selected: {_kind},
                onSelectionChanged: (v) => setState(() => _kind = v.first),
              ),
            ],
            const SizedBox(height: 12),
            TextField(
              controller: _account,
              keyboardType: TextInputType.number,
              inputFormatters: [FilteringTextInputFormatter.digitsOnly],
              decoration: InputDecoration(labelText: _kind == 'card' ? 'Card number' : 'Wallet phone number'),
            ),
            const SizedBox(height: 8),
            const Text('Only a secure token and the last 4 digits are stored.', style: TextStyle(color: Lav.inkFaint, fontSize: 12)),
            const SizedBox(height: 16),
            FilledButton(onPressed: _busy ? null : _start, child: const Text('Continue')),
          ] else ...[
            Text('Enter the verification code to authenticate this method.${_devCode != null ? '\nDevelopment code: $_devCode' : ''}'),
            const SizedBox(height: 12),
            TextField(controller: _otp, keyboardType: TextInputType.number, maxLength: 6, decoration: const InputDecoration(labelText: 'Verification code', counterText: '')),
            const SizedBox(height: 16),
            FilledButton(onPressed: _busy ? null : _verify, child: const Text('Verify & save')),
          ],
        ]),
      );
}
