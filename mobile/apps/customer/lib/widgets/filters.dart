import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';

import '../state.dart';

/// Filter chips: price range, availability, fast delivery and sort.
class FilterBar extends StatelessWidget {
  const FilterBar({super.key, required this.query, required this.onChanged});

  final ProductQuery query;
  final ValueChanged<ProductQuery> onChanged;

  ProductQuery _copy({double? min, double? max, bool clearPrice = false, bool? inStock, bool? fast, String? sort}) => ProductQuery(
        categoryId: query.categoryId,
        q: query.q,
        minPrice: clearPrice ? null : (min ?? query.minPrice),
        maxPrice: clearPrice ? null : (max ?? query.maxPrice),
        inStock: inStock ?? query.inStock,
        fastOnly: fast ?? query.fastOnly,
        sort: sort ?? query.sort,
      );

  @override
  Widget build(BuildContext context) {
    final priceSet = query.minPrice != null || query.maxPrice != null;
    return SizedBox(
      height: 52,
      child: ListView(scrollDirection: Axis.horizontal, padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8), children: [
        FilterChip(
          avatar: const Icon(Icons.bolt, size: 16),
          label: const Text('Under 15 min'),
          selected: query.fastOnly,
          onSelected: (v) => onChanged(_copy(fast: v)),
        ),
        const SizedBox(width: 8),
        FilterChip(label: const Text('In stock'), selected: query.inStock, onSelected: (v) => onChanged(_copy(inStock: v))),
        const SizedBox(width: 8),
        FilterChip(
          label: Text(priceSet ? '${query.minPrice?.round() ?? 0}–${query.maxPrice?.round() ?? '∞'} ETB' : 'Price'),
          selected: priceSet,
          onSelected: (_) => _pickPrice(context),
        ),
        const SizedBox(width: 8),
        PopupMenuButton<String>(
          onSelected: (v) => onChanged(_copy(sort: v)),
          itemBuilder: (_) => const [
            PopupMenuItem(value: '', child: Text('Relevance')),
            PopupMenuItem(value: 'price_asc', child: Text('Price: low to high')),
            PopupMenuItem(value: 'price_desc', child: Text('Price: high to low')),
            PopupMenuItem(value: 'popular', child: Text('Popularity')),
          ],
          child: Chip(avatar: const Icon(Icons.sort, size: 16), label: Text(query.sort.isEmpty ? 'Sort' : humanize(query.sort))),
        ),
      ]),
    );
  }

  Future<void> _pickPrice(BuildContext context) async {
    var range = RangeValues(query.minPrice ?? 0, query.maxPrice ?? 2000);
    final res = await showModalBottomSheet<RangeValues?>(
      context: context,
      showDragHandle: true,
      builder: (c) => StatefulBuilder(
        builder: (c, set) => Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Text('Price: ${range.start.round()} – ${range.end.round()} ETB', style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700)),
            RangeSlider(values: range, min: 0, max: 2000, divisions: 40, onChanged: (v) => set(() => range = v)),
            Row(children: [
              Expanded(child: OutlinedButton(onPressed: () => Navigator.pop(c, const RangeValues(-1, -1)), child: const Text('Clear'))),
              const SizedBox(width: 12),
              Expanded(child: FilledButton(onPressed: () => Navigator.pop(c, range), child: const Text('Apply'))),
            ]),
          ]),
        ),
      ),
    );
    if (res == null) return;
    onChanged(res.start < 0 ? _copy(clearPrice: true) : _copy(min: res.start, max: res.end));
  }
}
