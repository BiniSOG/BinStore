import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../state.dart';
import '../ui/style.dart';
import '../widgets/filters.dart';
import '../widgets/product_card.dart';

class CategoryScreen extends ConsumerStatefulWidget {
  const CategoryScreen({super.key, required this.categoryId, required this.title});

  final String categoryId;
  final String title;

  @override
  ConsumerState<CategoryScreen> createState() => _CategoryScreenState();
}

class _CategoryScreenState extends ConsumerState<CategoryScreen> {
  late ProductQuery _query = ProductQuery(categoryId: widget.categoryId);

  @override
  Widget build(BuildContext context) {
    final products = ref.watch(productsProvider(_query));
    return LavScaffold(
      appBar: AppBar(title: Text(widget.title)),
      bottomNavigationBar: const CartBar(),
      body: Column(children: [
        FilterBar(query: _query, onChanged: (q) => setState(() => _query = q)),
        Expanded(
          child: AsyncView(
            value: products,
            onRetry: () => ref.invalidate(productsProvider(_query)),
            builder: (list) => list.isEmpty
                ? const EmptyState(icon: Icons.inventory_2_outlined, title: 'No products found', subtitle: 'Try removing some filters.')
                : ProductGrid(products: list),
          ),
        ),
      ]),
    );
  }
}
