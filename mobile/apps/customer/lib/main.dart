import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'router.dart';
import 'ui/style.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final session = SessionStore('customer');
  await session.load();
  runApp(ProviderScope(
    overrides: [sessionStoreProvider.overrideWithValue(session)],
    child: const CustomerApp(),
  ));
}

class CustomerApp extends ConsumerWidget {
  const CustomerApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return MaterialApp.router(
      title: 'BinStore',
      debugShowCheckedModeBanner: false,
      theme: customerTheme(),
      routerConfig: ref.watch(routerProvider),
      builder: (context, child) => RealtimeListener(child: child!),
    );
  }
}
