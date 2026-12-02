import 'package:binstore_core/binstore_core.dart';
import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';

/// Inventory: low stock (< 5) highlighted yellow, stock 0 shown as out of stock.
class ProductsTab extends ConsumerStatefulWidget {
  const ProductsTab({super.key});

  @override
  ConsumerState<ProductsTab> createState() => _ProductsTabState();
}

class _ProductsTabState extends ConsumerState<ProductsTab> {
  String _filter = '';
  String _q = '';

  Future<void> _bulkUpload() async {
    final file = await FilePicker.pickFile(type: FileType.custom, allowedExtensions: ['csv']);
    if (file?.path == null || !mounted) return;
    await guard(context, () async {
      final r = await ref.read(apiProvider).postFile<Map<String, dynamic>>('/merchant/products/bulk', file!.path!, file.name);
      ref.invalidate(productsProvider);
      if (!mounted) return;
      final errors = (r['errors'] as List).cast<Map>();
      await showDialog<void>(
        context: context,
        builder: (c) => AlertDialog(
          title: const Text('CSV upload complete'),
          content: SingleChildScrollView(
            child: Text([
              '${r['created']} created · ${r['updated']} updated · ${r['failed']} failed',
              for (final e in errors) 'Row ${e['row']}: ${e['message']}',
            ].join('\n')),
          ),
          actions: [TextButton(onPressed: () => Navigator.pop(c), child: const Text('OK'))],
        ),
      );
    });
  }

  @override
  Widget build(BuildContext context) {
    final products = ref.watch(productsProvider((_filter, _q)));
    return Scaffold(
      appBar: AppBar(title: const Text('Products & stock'), actions: [
        IconButton(tooltip: 'Bulk upload CSV', onPressed: _bulkUpload, icon: const Icon(Icons.upload_file)),
      ]),
      floatingActionButton: FloatingActionButton.extended(onPressed: () => context.push('/product'), icon: const Icon(Icons.add), label: const Text('Product')),
      body: Column(children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 12, 12, 0),
          child: TextField(
            decoration: const InputDecoration(hintText: 'Search name or SKU', prefixIcon: Icon(Icons.search), isDense: true),
            onSubmitted: (v) => setState(() => _q = v.trim()),
          ),
        ),
        SizedBox(
          height: 52,
          child: ListView(scrollDirection: Axis.horizontal, padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8), children: [
            for (final f in const [('', 'All'), ('low', 'Low stock'), ('out', 'Out of stock')])
              Padding(padding: const EdgeInsets.only(right: 8), child: ChoiceChip(label: Text(f.$2), selected: _filter == f.$1, onSelected: (_) => setState(() => _filter = f.$1))),
          ]),
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: () async => ref.invalidate(productsProvider),
            child: AsyncView(
              value: products,
              onRetry: () => ref.invalidate(productsProvider),
              builder: (list) => list.isEmpty
                  ? ListView(children: const [EmptyState(icon: Icons.inventory_2_outlined, title: 'No products', subtitle: 'Add products one by one or upload a CSV.')])
                  : ListView.separated(
                      padding: const EdgeInsets.only(bottom: 90),
                      itemCount: list.length,
                      separatorBuilder: (_, _) => const Divider(height: 1),
                      itemBuilder: (_, i) => _ProductRow(product: list[i]),
                    ),
            ),
          ),
        ),
      ]),
    );
  }
}

class _ProductRow extends ConsumerWidget {
  const _ProductRow({required this.product});

  final Product product;

  Future<void> _editStock(BuildContext context, WidgetRef ref) async {
    final ctrl = TextEditingController(text: '${product.stock}');
    final value = await showDialog<int>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text('Stock · ${product.name}'),
        content: TextField(controller: ctrl, autofocus: true, keyboardType: TextInputType.number, inputFormatters: [FilteringTextInputFormatter.digitsOnly], decoration: const InputDecoration(labelText: 'Units in stock')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(c), child: const Text('Cancel')),
          TextButton(onPressed: () => Navigator.pop(c, 0), child: const Text('Set out of stock')),
          FilledButton(style: FilledButton.styleFrom(minimumSize: const Size(0, 44)), onPressed: () => Navigator.pop(c, int.tryParse(ctrl.text) ?? 0), child: const Text('Save')),
        ],
      ),
    );
    if (value == null || !context.mounted) return;
    final ok = await guard(context, () => ref.read(apiProvider).patch<dynamic>('/merchant/products/${product.id}/stock', {'stock': value}), success: 'Stock updated');
    if (ok) ref.invalidate(productsProvider);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final p = product;
    return Container(
      color: p.lowStock ? BrandColors.lowStock : null,
      child: ListTile(
        leading: Opacity(opacity: p.inStock ? 1 : 0.5, child: NetImage(p.imageUrl, size: 48, radius: 10)),
        title: Text(p.name, style: const TextStyle(fontWeight: FontWeight.w600)),
        subtitle: Text('${p.sku} · ${etb(p.price)}${p.isActive ? '' : ' · hidden'}'),
        onTap: () => context.push('/product', extra: p),
        trailing: InkWell(
          onTap: () => _editStock(context, ref),
          borderRadius: BorderRadius.circular(10),
          child: Padding(
            padding: const EdgeInsets.all(6),
            child: Column(mainAxisAlignment: MainAxisAlignment.center, crossAxisAlignment: CrossAxisAlignment.end, children: [
              Text('${p.stock}', style: TextStyle(fontSize: 18, fontWeight: FontWeight.w900, color: !p.inStock ? BrandColors.danger : (p.lowStock ? BrandColors.warning : BrandColors.ink))),
              Text(!p.inStock ? 'Out of stock' : (p.lowStock ? 'Low stock' : 'in stock'), style: const TextStyle(fontSize: 11, color: BrandColors.inkSoft)),
            ]),
          ),
        ),
      ),
    );
  }
}
