import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:image_picker/image_picker.dart';

import '../state.dart';

class ProductFormScreen extends ConsumerStatefulWidget {
  const ProductFormScreen({super.key, this.product});

  final Product? product;

  @override
  ConsumerState<ProductFormScreen> createState() => _ProductFormScreenState();
}

class _ProductFormScreenState extends ConsumerState<ProductFormScreen> {
  late final p = widget.product;
  late final _name = TextEditingController(text: p?.name);
  late final _sku = TextEditingController(text: p?.sku);
  late final _desc = TextEditingController(text: p?.description);
  late final _price = TextEditingController(text: p == null ? '' : '${p!.price}');
  late final _mrp = TextEditingController(text: p == null || p!.mrp == 0 ? '' : '${p!.mrp}');
  late final _unit = TextEditingController(text: p?.unit);
  late final _stock = TextEditingController(text: '${p?.stock ?? 0}');
  late final _threshold = TextEditingController(text: '${p?.lowStockThreshold ?? 5}');
  late final _shelf = TextEditingController(text: p?.shelfLocation);
  late String? _categoryId = p?.categoryId;
  late String _image = p?.imageUrl ?? '';
  late bool _active = p?.isActive ?? true;
  bool _busy = false;
  Map<String, dynamic> _errors = {};

  Future<void> _pickImage(ImageSource src) async {
    final f = await ImagePicker().pickImage(source: src, imageQuality: 80, maxWidth: 1200);
    if (f == null || !mounted) return;
    setState(() => _busy = true);
    await guard(context, () async {
      final url = await ref.read(apiProvider).upload(f, 'product');
      setState(() => _image = url);
    });
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _save() async {
    setState(() {
      _busy = true;
      _errors = {};
    });
    final body = {
      'name': _name.text.trim(),
      'sku': _sku.text.trim(),
      'description': _desc.text.trim(),
      'price': double.tryParse(_price.text) ?? 0,
      'mrp': double.tryParse(_mrp.text) ?? 0,
      'unit': _unit.text.trim(),
      'stock': int.tryParse(_stock.text) ?? 0,
      'low_stock_threshold': int.tryParse(_threshold.text) ?? 5,
      'shelf_location': _shelf.text.trim(),
      'category_id': _categoryId,
      'image_url': _image,
      'is_active': _active,
    };
    try {
      final api = ref.read(apiProvider);
      if (p == null) {
        await api.post<dynamic>('/merchant/products', body);
      } else {
        await api.put<dynamic>('/merchant/products/${p!.id}', body);
      }
      ref.invalidate(productsProvider);
      if (mounted) {
        showMessage(context, p == null ? 'Product is live in the app' : 'Product updated');
        context.pop();
      }
    } on ApiException catch (e) {
      setState(() => _errors = e.details);
      if (mounted) showMessage(context, e.display, error: true);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _tf(TextEditingController c, String label, String key, {TextInputType? type, int lines = 1}) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: TextField(controller: c, keyboardType: type, maxLines: lines, decoration: InputDecoration(labelText: label, errorText: _errors[key] as String?)),
      );

  @override
  Widget build(BuildContext context) {
    final cats = ref.watch(categoriesProvider).value ?? const [];
    return Scaffold(
      appBar: AppBar(title: Text(p == null ? 'Add product' : 'Edit product'), actions: [
        if (p != null)
          IconButton(
            icon: const Icon(Icons.delete_outline),
            onPressed: () async {
              final ok = await guard(context, () => ref.read(apiProvider).delete<dynamic>('/merchant/products/${p!.id}'), success: 'Product deleted');
              if (ok && context.mounted) {
                ref.invalidate(productsProvider);
                context.pop();
              }
            },
          ),
      ]),
      body: ListView(padding: const EdgeInsets.all(16), children: [
        Center(
          child: Column(children: [
            NetImage(_image, size: 120),
            Row(mainAxisAlignment: MainAxisAlignment.center, children: [
              TextButton.icon(onPressed: _busy ? null : () => _pickImage(ImageSource.camera), icon: const Icon(Icons.photo_camera_outlined), label: const Text('Camera')),
              TextButton.icon(onPressed: _busy ? null : () => _pickImage(ImageSource.gallery), icon: const Icon(Icons.photo_library_outlined), label: const Text('Gallery')),
            ]),
          ]),
        ),
        _tf(_name, 'Product name *', 'name'),
        _tf(_sku, 'SKU *', 'sku'),
        Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: DropdownButtonFormField<String?>(
            initialValue: _categoryId,
            decoration: const InputDecoration(labelText: 'Category'),
            items: [const DropdownMenuItem(value: null, child: Text('—')), for (final c in cats) DropdownMenuItem(value: c.id, child: Text(c.name))],
            onChanged: (v) => setState(() => _categoryId = v),
          ),
        ),
        Row(children: [
          Expanded(child: _tf(_price, 'Price (ETB) *', 'price', type: const TextInputType.numberWithOptions(decimal: true))),
          const SizedBox(width: 12),
          Expanded(child: _tf(_mrp, 'MRP (ETB)', 'mrp', type: const TextInputType.numberWithOptions(decimal: true))),
        ]),
        Row(children: [
          Expanded(child: _tf(_stock, 'Stock', 'stock', type: TextInputType.number)),
          const SizedBox(width: 12),
          Expanded(child: _tf(_threshold, 'Low-stock alert at', 'low_stock_threshold', type: TextInputType.number)),
        ]),
        Row(children: [
          Expanded(child: _tf(_unit, 'Unit (e.g. 500 g)', 'unit')),
          const SizedBox(width: 12),
          Expanded(child: _tf(_shelf, 'Shelf location', 'shelf_location')),
        ]),
        _tf(_desc, 'Description', 'description', lines: 3),
        SwitchListTile(contentPadding: EdgeInsets.zero, value: _active, onChanged: (v) => setState(() => _active = v), title: const Text('Visible to customers')),
        const SizedBox(height: 12),
        FilledButton(onPressed: _busy ? null : _save, child: const Text('Save product')),
      ]),
    );
  }
}
