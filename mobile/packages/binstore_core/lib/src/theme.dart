import 'package:flutter/material.dart';

/// BinStore brand colors.
class BrandColors {
  static const green = Color(0xFF0B7A3E);
  static const greenDark = Color(0xFF08602F);
  static const greenSoft = Color(0xFFE6F4EC);
  static const yellow = Color(0xFFFFC83D);
  static const ink = Color(0xFF14201A);
  static const inkSoft = Color(0xFF4B5A52);
  static const inkFaint = Color(0xFF85918A);
  static const line = Color(0xFFE3E8E5);
  static const canvas = Color(0xFFF7F9F8);
  static const danger = Color(0xFFD92D20);
  static const warning = Color(0xFFF79009);
  static const lowStock = Color(0xFFFFF7D6);
}

ThemeData buildTheme({Color seed = BrandColors.green}) {
  final scheme = ColorScheme.fromSeed(seedColor: seed, primary: seed, secondary: BrandColors.yellow, surface: Colors.white);
  final base = ThemeData(useMaterial3: true, colorScheme: scheme, scaffoldBackgroundColor: BrandColors.canvas);
  return base.copyWith(
    appBarTheme: const AppBarTheme(backgroundColor: Colors.white, foregroundColor: BrandColors.ink, elevation: 0, scrolledUnderElevation: 1, centerTitle: false),
    cardTheme: CardThemeData(
      color: Colors.white,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16), side: const BorderSide(color: BrandColors.line)),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(minimumSize: const Size.fromHeight(50), shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)), textStyle: const TextStyle(fontSize: 16, fontWeight: FontWeight.w700)),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(minimumSize: const Size(0, 44), shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12))),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: Colors.white,
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(12), borderSide: const BorderSide(color: BrandColors.line)),
      enabledBorder: OutlineInputBorder(borderRadius: BorderRadius.circular(12), borderSide: const BorderSide(color: BrandColors.line)),
    ),
    chipTheme: base.chipTheme.copyWith(shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20))),
    snackBarTheme: const SnackBarThemeData(behavior: SnackBarBehavior.floating),
  );
}
