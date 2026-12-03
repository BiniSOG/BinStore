import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../state.dart';
import '../ui/style.dart';

/// Live promo codes; tapping one applies it at checkout.
class OffersScreen extends ConsumerWidget {
  const OffersScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) => LavScaffold(
        title: 'Offers & deals',
        body: AsyncView(
          value: ref.watch(couponsProvider),
          onRetry: () => ref.invalidate(couponsProvider),
          builder: (list) => list.isEmpty
              ? const EmptyState(icon: Icons.card_giftcard_rounded, title: 'No offers right now', subtitle: 'Check back soon for new deals.')
              : ListView.separated(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
                  itemCount: list.length,
                  separatorBuilder: (_, _) => const SizedBox(height: 12),
                  itemBuilder: (_, i) {
                    final c = list[i];
                    final headline = switch (c['discount_type']) {
                      'percent' => '${(c['discount_value'] as num).round()}% OFF',
                      'flat' => '${(c['discount_value'] as num).round()} ETB OFF',
                      _ => 'FREE DELIVERY',
                    };
                    final min = (c['min_order'] as num?) ?? 0;
                    return SoftCard(
                      padding: EdgeInsets.zero,
                      child: Row(children: [
                        Container(
                          width: 110,
                          height: 120,
                          decoration: BoxDecoration(
                            borderRadius: const BorderRadius.horizontal(left: Radius.circular(22)),
                            gradient: LinearGradient(colors: promoGradients[i % promoGradients.length]),
                          ),
                          alignment: Alignment.center,
                          padding: const EdgeInsets.all(8),
                          child: Text(headline, textAlign: TextAlign.center, style: const TextStyle(color: Colors.white, fontSize: 20, fontWeight: FontWeight.w900, height: 1.1)),
                        ),
                        Expanded(
                          child: Padding(
                            padding: const EdgeInsets.all(14),
                            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                              Text('${c['title']}', style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 16, color: Lav.ink)),
                              const SizedBox(height: 4),
                              Text([if ('${c['description']}'.isNotEmpty) '${c['description']}', if (min > 0) 'Min. order ${etb(min)}', if (c['first_order_only'] == true) 'First order only'].join(' · '),
                                  style: const TextStyle(color: Lav.inkSoft, fontSize: 13)),
                              const SizedBox(height: 10),
                              Row(children: [
                                Container(
                                  padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                                  decoration: BoxDecoration(color: Lav.primarySoft, borderRadius: BorderRadius.circular(8)),
                                  child: Text('${c['code']}', style: const TextStyle(fontWeight: FontWeight.w900, color: Lav.primary, letterSpacing: 1)),
                                ),
                                const Spacer(),
                                TextButton(
                                  onPressed: () {
                                    Clipboard.setData(ClipboardData(text: '${c['code']}'));
                                    ref.read(pendingCouponProvider.notifier).set('${c['code']}');
                                    context.go('/cart');
                                  },
                                  child: const Text('Use'),
                                ),
                              ]),
                            ]),
                          ),
                        ),
                      ]),
                    );
                  },
                ),
        ),
      );
}
