import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../state.dart';
import '../ui/style.dart';
import '../widgets/product_card.dart';
import 'home.dart' show CategoryCircles;

/// All categories ("See All") as round icons.
class CategoriesScreen extends ConsumerWidget {
  const CategoriesScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) => LavScaffold(
        title: 'All categories',
        bottomNavigationBar: const CartBar(),
        body: AsyncView(
          value: ref.watch(categoriesProvider),
          onRetry: () => ref.invalidate(categoriesProvider),
          builder: (cats) => ListView(padding: const EdgeInsets.only(top: 8, bottom: 24), children: [
            SoftCard(
              margin: const EdgeInsets.symmetric(horizontal: 16),
              padding: const EdgeInsets.symmetric(vertical: 16),
              child: CategoryCircles(categories: cats, perRow: 4),
            ),
          ]),
        ),
      );
}
