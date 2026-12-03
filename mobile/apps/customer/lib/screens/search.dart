import 'dart:async';

import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../state.dart';
import '../ui/style.dart';
import '../widgets/filters.dart';
import '../widgets/product_card.dart';

/// Search with debounced autocomplete suggestions.
class SearchScreen extends ConsumerStatefulWidget {
  const SearchScreen({super.key, this.initial = ''});

  final String initial;

  @override
  ConsumerState<SearchScreen> createState() => _SearchScreenState();
}

class _SearchScreenState extends ConsumerState<SearchScreen> {
  late final _ctrl = TextEditingController(text: widget.initial);
  Timer? _debounce;
  String _typed = '';
  ProductQuery? _query;

  @override
  void initState() {
    super.initState();
    if (widget.initial.isNotEmpty) _query = ProductQuery(q: widget.initial);
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _ctrl.dispose();
    super.dispose();
  }

  void _onChanged(String v) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 250), () => setState(() {
          _typed = v;
          _query = null;
        }));
  }

  void _submit(String v) {
    if (v.trim().isEmpty) return;
    _ctrl.text = v;
    FocusScope.of(context).unfocus();
    setState(() => _query = ProductQuery(q: v.trim()));
  }

  @override
  Widget build(BuildContext context) {
    return LavScaffold(
      appBar: AppBar(
        titleSpacing: 0,
        title: TextField(
          controller: _ctrl,
          autofocus: widget.initial.isEmpty,
          textInputAction: TextInputAction.search,
          onChanged: _onChanged,
          onSubmitted: _submit,
          decoration: InputDecoration(
            hintText: 'Search for groceries & essentials',
            border: InputBorder.none,
            enabledBorder: InputBorder.none,
            filled: false,
            suffixIcon: _ctrl.text.isEmpty
                ? null
                : IconButton(
                    icon: const Icon(Icons.close),
                    onPressed: () => setState(() {
                      _ctrl.clear();
                      _typed = '';
                      _query = null;
                    }),
                  ),
          ),
        ),
      ),
      bottomNavigationBar: const CartBar(),
      body: _query != null ? _results() : _suggestions(),
    );
  }

  Widget _suggestions() {
    if (_typed.trim().isEmpty) {
      return const EmptyState(icon: Icons.search, title: 'What are you looking for?', subtitle: 'Search across thousands of products.');
    }
    final s = ref.watch(suggestionsProvider(_typed));
    return AsyncView(
      value: s,
      builder: (list) => ListView(children: [
        for (final name in list)
          ListTile(leading: const Icon(Icons.search, color: Lav.inkFaint), title: Text(name), onTap: () => _submit(name)),
        ListTile(
          leading: const Icon(Icons.arrow_forward, color: Lav.primary),
          title: Text('See all results for "$_typed"', style: const TextStyle(color: Lav.primary, fontWeight: FontWeight.w700)),
          onTap: () => _submit(_typed),
        ),
      ]),
    );
  }

  Widget _results() {
    final q = _query!;
    final res = ref.watch(productsProvider(q));
    return Column(children: [
      FilterBar(query: q, onChanged: (nq) => setState(() => _query = nq)),
      Expanded(
        child: AsyncView(
          value: res,
          onRetry: () => ref.invalidate(productsProvider(q)),
          builder: (list) => list.isEmpty
              ? EmptyState(icon: Icons.search_off, title: 'No results for "${q.q}"', subtitle: 'Check the spelling or try a different word.')
              : ProductGrid(products: list),
        ),
      ),
    ]);
  }
}
