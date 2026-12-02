import 'dart:async';

import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../state.dart';

/// Active orders sorted by promise time, with accept / reject / packed actions.
class OrdersTab extends ConsumerStatefulWidget {
  const OrdersTab({super.key});

  @override
  ConsumerState<OrdersTab> createState() => _OrdersTabState();
}

class _OrdersTabState extends ConsumerState<OrdersTab> {
  bool _past = false;
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(seconds: 15), (_) {
      ref.invalidate(activeOrdersProvider);
      if (mounted) setState(() {}); // refresh countdowns
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final dash = ref.watch(dashboardProvider).value;
    final orders = ref.watch(_past ? pastOrdersProvider : activeOrdersProvider);
    return Scaffold(
      appBar: AppBar(
        title: const Text('Orders'),
        bottom: PreferredSize(
          preferredSize: const Size.fromHeight(56),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
            child: SegmentedButton<bool>(
              segments: const [ButtonSegment(value: false, label: Text('Active')), ButtonSegment(value: true, label: Text('Past'))],
              selected: {_past},
              onSelectionChanged: (v) => setState(() => _past = v.first),
            ),
          ),
        ),
      ),
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(activeOrdersProvider);
          ref.invalidate(pastOrdersProvider);
          ref.invalidate(dashboardProvider);
        },
        child: AsyncView(
          value: orders,
          onRetry: () => ref.invalidate(_past ? pastOrdersProvider : activeOrdersProvider),
          builder: (list) => ListView(padding: const EdgeInsets.all(12), children: [
            if (!_past && dash != null)
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Row(children: [
                  _stat('Today', etb((dash['today_sales'] as num?) ?? 0)),
                  _stat('To accept', '${dash['pending_accept']}'),
                  _stat('To pack', '${dash['to_pack']}'),
                ]),
              ),
            if (list.isEmpty)
              EmptyState(icon: Icons.inbox_outlined, title: _past ? 'No past orders' : 'No active orders', subtitle: _past ? null : 'New orders appear here with a sound alert.'),
            for (final o in list) _OrderCard(order: o, past: _past),
          ]),
        ),
      ),
    );
  }

  Widget _stat(String label, String value) => Expanded(
        child: Card(
          margin: const EdgeInsets.symmetric(horizontal: 4),
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(label, style: const TextStyle(color: BrandColors.inkSoft, fontSize: 12)),
              Text(value, style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 16)),
            ]),
          ),
        ),
      );
}

class _OrderCard extends ConsumerStatefulWidget {
  const _OrderCard({required this.order, required this.past});

  final Order order;
  final bool past;

  @override
  ConsumerState<_OrderCard> createState() => _OrderCardState();
}

class _OrderCardState extends ConsumerState<_OrderCard> {
  bool _busy = false;

  Future<void> _act(String action, [Map<String, dynamic>? body]) async {
    setState(() => _busy = true);
    final ok = await guard(context, () => ref.read(apiProvider).post<dynamic>('/merchant/orders/${widget.order.id}/$action', body));
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) {
      ref.invalidate(activeOrdersProvider);
      ref.invalidate(dashboardProvider);
    }
  }

  Future<void> _reject() async {
    final ctrl = TextEditingController();
    final reason = await showDialog<String>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text('Reject #${widget.order.number}?'),
        content: Column(mainAxisSize: MainAxisSize.min, children: [
          const Text('The customer will be refunded and notified.'),
          const SizedBox(height: 12),
          TextField(controller: ctrl, decoration: const InputDecoration(labelText: 'Reason')),
          Wrap(spacing: 6, children: [
            for (final r in ['Items out of stock', 'Store closing', 'Too busy'])
              ActionChip(label: Text(r), onPressed: () => ctrl.text = r),
          ]),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c), child: const Text('Back')),
          FilledButton(style: FilledButton.styleFrom(backgroundColor: BrandColors.danger, minimumSize: const Size(0, 44)), onPressed: () => Navigator.pop(c, ctrl.text), child: const Text('Reject')),
        ],
      ),
    );
    if (reason != null && reason.trim().isNotEmpty) await _act('reject', {'reason': reason.trim()});
  }

  @override
  Widget build(BuildContext context) {
    final o = widget.order;
    final mins = o.promiseAt?.difference(DateTime.now()).inMinutes ?? 0;
    final urgent = !widget.past && mins < 5;
    return Card(
      margin: const EdgeInsets.only(bottom: 12),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16), side: BorderSide(color: urgent ? BrandColors.danger : BrandColors.line, width: urgent ? 1.5 : 1)),
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Text('#${o.number}', style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w900)),
            const SizedBox(width: 8),
            StatusChip(o.status),
            const Spacer(),
            if (!widget.past)
              Text(mins >= 0 ? '$mins min left' : '${-mins} min late', style: TextStyle(fontWeight: FontWeight.w800, color: urgent ? BrandColors.danger : BrandColors.inkSoft))
            else
              Text(shortDateTime(o.placedAt), style: const TextStyle(color: BrandColors.inkFaint, fontSize: 12)),
          ]),
          const SizedBox(height: 10),
          Container(
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(color: BrandColors.canvas, borderRadius: BorderRadius.circular(10)),
            child: Column(children: [
              for (final i in o.items)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 2),
                  child: Row(children: [
                    Text('${i.quantity}×', style: const TextStyle(fontWeight: FontWeight.w900)),
                    const SizedBox(width: 8),
                    Expanded(child: Text('${i.name} ${i.unit}')),
                    Text(etb(i.lineTotal), style: const TextStyle(color: BrandColors.inkSoft)),
                  ]),
                ),
            ]),
          ),
          if (o.notes.isNotEmpty) Padding(padding: const EdgeInsets.only(top: 8), child: Text('Note: ${o.notes}', style: const TextStyle(color: BrandColors.warning))),
          if (o.driverName.isNotEmpty) Padding(padding: const EdgeInsets.only(top: 8), child: Text('Rider: ${o.driverName} · ${o.driverVehicle}')),
          if (o.reason.isNotEmpty) Padding(padding: const EdgeInsets.only(top: 8), child: Text('Reason: ${o.reason}', style: const TextStyle(color: BrandColors.danger))),
          const SizedBox(height: 10),
          Row(children: [
            Text(etb(o.subtotal), style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 16)),
            const Spacer(),
            if (_busy) const SizedBox(width: 24, height: 24, child: CircularProgressIndicator(strokeWidth: 2.5)),
            if (!_busy && o.status == 'placed') ...[
              OutlinedButton(onPressed: _reject, child: const Text('Reject')),
              const SizedBox(width: 8),
              FilledButton(style: FilledButton.styleFrom(minimumSize: const Size(110, 44)), onPressed: () => _act('accept'), child: const Text('Accept')),
            ],
            if (!_busy && o.status == 'confirmed')
              FilledButton.icon(style: FilledButton.styleFrom(minimumSize: const Size(0, 44)), onPressed: () => _act('packed'), icon: const Icon(Icons.inventory), label: const Text('Mark packed')),
            if (o.status == 'packed') const Text('Finding a rider…', style: TextStyle(color: BrandColors.inkSoft)),
          ]),
        ]),
      ),
    );
  }
}
