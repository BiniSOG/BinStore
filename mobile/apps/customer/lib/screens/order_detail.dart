import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:image_picker/image_picker.dart';

import '../state.dart';
import '../ui/style.dart';
import '../widgets/product_card.dart';

final _issuesProvider = FutureProvider.autoDispose.family<List<Map<String, dynamic>>, String>((ref, id) async {
  final list = await ref.watch(apiProvider).get<List<dynamic>>('/orders/$id/issues');
  return list.map((e) => Map<String, dynamic>.from(e as Map)).toList();
});

class OrderDetailScreen extends ConsumerWidget {
  const OrderDetailScreen({super.key, required this.orderId});

  final String orderId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final order = ref.watch(orderProvider(orderId));
    return LavScaffold(
      appBar: AppBar(title: Text(order.value == null ? 'Order' : 'Order #${order.value!.number}')),
      body: AsyncView(
        value: order,
        onRetry: () => ref.invalidate(orderProvider(orderId)),
        builder: (o) {
          final issues = ref.watch(_issuesProvider(o.id)).value ?? const [];
          return ListView(padding: const EdgeInsets.all(12), children: [
            Card(
              child: ListTile(
                title: Text(o.storeName, style: const TextStyle(fontWeight: FontWeight.w700)),
                subtitle: Text('Placed ${shortDateTime(o.placedAt ?? o.createdAt)}\nTo: ${o.dropAddress}'),
                isThreeLine: true,
                trailing: StatusChip(o.status),
              ),
            ),
            if (o.isActive && o.status != 'pending_payment')
              Padding(
                padding: const EdgeInsets.only(top: 10),
                child: FilledButton.icon(onPressed: () => context.push('/track/${o.id}'), icon: const Icon(Icons.map_outlined), label: const Text('Track order')),
              ),
            if (o.status == 'pending_payment')
              Padding(
                padding: const EdgeInsets.only(top: 10),
                child: FilledButton(onPressed: () => context.push('/pay/${o.id}'), child: const Text('Complete payment')),
              ),
            const SectionTitle('Items'),
            Card(
              child: Column(children: [
                for (final i in o.items)
                  ListTile(
                    leading: ProductThumb(url: i.imageUrl, size: 44, radius: 12),
                    title: Text(i.name),
                    subtitle: Text('${i.quantity} × ${etb(i.unitPrice)}'),
                    trailing: Text(etb(i.lineTotal), style: const TextStyle(fontWeight: FontWeight.w700)),
                  ),
              ]),
            ),
            const SectionTitle('Bill'),
            Card(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(children: [
                  KeyValueRow('Items total', etb(o.subtotal)),
                  if (o.discount > 0) KeyValueRow('Discount ${o.couponCode}', '− ${etb(o.discount)}', color: Lav.primary),
                  KeyValueRow('Delivery fee', o.deliveryFee == 0 ? 'FREE' : etb(o.deliveryFee)),
                  if (o.tip > 0) KeyValueRow('Tip', etb(o.tip)),
                  const Divider(),
                  KeyValueRow('Paid via ${humanize(o.paymentMethod)}', etb(o.total), bold: true),
                  if (o.refundedAmount > 0) KeyValueRow('Refunded', etb(o.refundedAmount), color: Lav.primary),
                ]),
              ),
            ),
            if (o.status == 'delivered') ...[
              const SectionTitle('Your rating'),
              if (o.rating != null)
                Card(child: ListTile(title: Text('★' * o.rating!, style: const TextStyle(color: Lav.primary, fontSize: 22)), subtitle: const Text('Thanks for your feedback!')))
              else
                _RateCard(order: o),
              SectionTitle('Problem with this order?', trailing: TextButton(onPressed: () => _reportIssue(context, ref, o), child: const Text('Report'))),
              for (final is_ in issues)
                Card(
                  child: ListTile(
                    title: Text(humanize('${is_['type']}')),
                    subtitle: Text('${is_['description']}'),
                    trailing: StatusChip(
                      '${is_['status']}' == 'refunded' ? 'succeeded' : '${is_['status']}',
                      label: '${is_['status']}' == 'refunded' ? 'Refunded ${etb((is_['refund_amount'] as num?) ?? 0)}' : humanize('${is_['status']}'),
                    ),
                  ),
                ),
            ],
          ]);
        },
      ),
    );
  }

  Future<void> _reportIssue(BuildContext context, WidgetRef ref, Order o) async {
    final submitted = await showModalBottomSheet<bool>(context: context, isScrollControlled: true, showDragHandle: true, builder: (_) => _IssueSheet(order: o));
    if (submitted == true) {
      ref.invalidate(_issuesProvider(o.id));
      ref.invalidate(orderProvider(o.id));
    }
  }
}

class _RateCard extends ConsumerStatefulWidget {
  const _RateCard({required this.order});

  final Order order;

  @override
  ConsumerState<_RateCard> createState() => _RateCardState();
}

class _RateCardState extends ConsumerState<_RateCard> {
  int _stars = 0;
  int _driverStars = 0;
  final _feedback = TextEditingController();
  bool _busy = false;

  @override
  void dispose() {
    _feedback.dispose();
    super.dispose();
  }

  Widget _starRow(int value, ValueChanged<int> onTap) => Row(children: [
        for (var i = 1; i <= 5; i++)
          IconButton(
            onPressed: () => onTap(i),
            icon: Icon(i <= value ? Icons.star_rounded : Icons.star_outline_rounded, color: Lav.primary, size: 36),
          ),
      ]);

  @override
  Widget build(BuildContext context) => Card(
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            const Text('How was your order?', style: TextStyle(fontWeight: FontWeight.w700)),
            _starRow(_stars, (v) => setState(() => _stars = v)),
            if (widget.order.driverName.isNotEmpty) ...[
              Text('Rate ${widget.order.driverName}', style: const TextStyle(fontWeight: FontWeight.w700)),
              _starRow(_driverStars, (v) => setState(() => _driverStars = v)),
            ],
            TextField(controller: _feedback, maxLines: 2, decoration: const InputDecoration(hintText: 'Tell us more (optional)')),
            const SizedBox(height: 10),
            FilledButton(
              onPressed: _stars == 0 || _busy
                  ? null
                  : () async {
                      setState(() => _busy = true);
                      final ok = await guard(
                        context,
                        () => ref.read(apiProvider).post<dynamic>('/orders/${widget.order.id}/rating', {
                          'stars': _stars,
                          if (_driverStars > 0) 'driver_stars': _driverStars,
                          'feedback': _feedback.text.trim(),
                        }),
                        success: 'Thanks for rating!',
                      );
                      if (mounted) setState(() => _busy = false);
                      if (ok) ref.invalidate(orderProvider(widget.order.id));
                    },
              child: const Text('Submit rating'),
            ),
          ]),
        ),
      );
}

/// Report a problem: wrong / missing / damaged items require item selection,
/// and wrong or damaged items require a photo. Valid reports are refunded.
class _IssueSheet extends ConsumerStatefulWidget {
  const _IssueSheet({required this.order});

  final Order order;

  @override
  ConsumerState<_IssueSheet> createState() => _IssueSheetState();
}

class _IssueSheetState extends ConsumerState<_IssueSheet> {
  String _type = 'wrong_item';
  final _desc = TextEditingController();
  final Map<String, int> _items = {};
  final List<String> _photos = [];
  bool _busy = false;

  static const _types = {
    'wrong_item': 'Wrong item received',
    'missing_item': 'Item missing',
    'damaged_item': 'Damaged / spilled item',
    'quality': 'Quality issue',
    'late_delivery': 'Delivered late',
    'other': 'Something else',
  };

  bool get _needsItems => const {'wrong_item', 'missing_item', 'damaged_item', 'quality'}.contains(_type);
  bool get _needsPhoto => _type == 'wrong_item' || _type == 'damaged_item';

  Future<void> _addPhoto(ImageSource src) async {
    final f = await ImagePicker().pickImage(source: src, imageQuality: 70, maxWidth: 1600);
    if (f == null || !mounted) return;
    setState(() => _busy = true);
    await guard(context, () async {
      final url = await ref.read(apiProvider).upload(f, 'issue');
      setState(() => _photos.add(url));
    });
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _submit() async {
    setState(() => _busy = true);
    final ok = await guard(
      context,
      () => ref.read(apiProvider).post<dynamic>('/orders/${widget.order.id}/issues', {
        'type': _type,
        'description': _desc.text.trim(),
        'photo_urls': _photos,
        'items': [for (final e in _items.entries) {'order_item_id': e.key, 'quantity': e.value}],
      }),
      success: 'Reported. Eligible refunds are issued automatically.',
    );
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) Navigator.pop(context, true);
  }

  @override
  Widget build(BuildContext context) => Padding(
        padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
        child: SafeArea(
          child: ListView(shrinkWrap: true, padding: const EdgeInsets.fromLTRB(16, 0, 16, 16), children: [
            const Text('Report a problem', style: TextStyle(fontSize: 20, fontWeight: FontWeight.w800)),
            const SizedBox(height: 12),
            DropdownButtonFormField<String>(
              initialValue: _type,
              items: [for (final e in _types.entries) DropdownMenuItem(value: e.key, child: Text(e.value))],
              onChanged: (v) => setState(() => _type = v!),
              decoration: const InputDecoration(labelText: 'What went wrong?'),
            ),
            if (_needsItems) ...[
              const SizedBox(height: 12),
              const Text('Which items?', style: TextStyle(fontWeight: FontWeight.w700)),
              for (final i in widget.order.items)
                CheckboxListTile(
                  contentPadding: EdgeInsets.zero,
                  value: _items.containsKey(i.id),
                  title: Text('${i.quantity}× ${i.name}'),
                  subtitle: Text(etb(i.lineTotal)),
                  onChanged: (v) => setState(() => v == true ? _items[i.id] = i.quantity : _items.remove(i.id)),
                ),
            ],
            const SizedBox(height: 8),
            TextField(controller: _desc, maxLines: 3, decoration: const InputDecoration(hintText: 'Describe the problem')),
            const SizedBox(height: 12),
            Text(_needsPhoto ? 'Photo (required)' : 'Photo (optional)', style: const TextStyle(fontWeight: FontWeight.w700)),
            const SizedBox(height: 8),
            Wrap(spacing: 8, runSpacing: 8, children: [
              for (final p in _photos) NetImage(p, size: 64),
              OutlinedButton.icon(onPressed: _busy ? null : () => _addPhoto(ImageSource.camera), icon: const Icon(Icons.photo_camera_outlined), label: const Text('Camera')),
              OutlinedButton.icon(onPressed: _busy ? null : () => _addPhoto(ImageSource.gallery), icon: const Icon(Icons.photo_library_outlined), label: const Text('Gallery')),
            ]),
            const SizedBox(height: 16),
            FilledButton(
              onPressed: _busy || (_needsPhoto && _photos.isEmpty) || (_needsItems && _items.isEmpty) ? null : _submit,
              child: const Text('Submit report'),
            ),
          ]),
        ),
      );
}
