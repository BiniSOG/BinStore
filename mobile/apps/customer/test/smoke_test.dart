import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:binstore_customer/main.dart';

void main() {
  testWidgets('signed-out user lands on the sign-in screen', (tester) async {
    final session = SessionStore('customer'); // not loaded → signed out
    await tester.pumpWidget(ProviderScope(overrides: [sessionStoreProvider.overrideWithValue(session)], child: const CustomerApp()));
    await tester.pumpAndSettle();
    expect(find.byType(TextField), findsWidgets);
    expect(find.textContaining('BinStore', findRichText: true), findsWidgets);
  });
}
