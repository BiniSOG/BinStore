import 'package:binstore_core/binstore_core.dart';
import 'package:flutter/material.dart';

/// Customer app palette: soft lavender surfaces with a violet accent.
class Lav {
  static const primary = Color(0xFF7C3AED);
  static const primaryDark = Color(0xFF5B21B6);
  static const primarySoft = Color(0xFFEDE4FF);
  static const bgTop = Color(0xFFEBDDFF);
  static const bgBottom = Color(0xFFF8F5FF);
  static const ink = Color(0xFF1F1A2E);
  static const inkSoft = Color(0xFF6B6480);
  static const inkFaint = Color(0xFF9E97B3);
  static const line = Color(0xFFECE6F7);

  /// Pastel tiles cycled for icons without their own color.
  static const pastels = [Color(0xFFEDE4FF), Color(0xFFFFE8EC), Color(0xFFE3F6EE), Color(0xFFFFF1DC), Color(0xFFE2EEFF), Color(0xFFFCE7F6)];
  static const accents = [Color(0xFF7C3AED), Color(0xFFE5484D), Color(0xFF14A36B), Color(0xFFE38A00), Color(0xFF2F6FED), Color(0xFFD23BA8)];
}

ThemeData customerTheme() {
  final base = buildTheme(seed: Lav.primary);
  final shape = RoundedRectangleBorder(borderRadius: BorderRadius.circular(20));
  return base.copyWith(
    scaffoldBackgroundColor: Lav.bgBottom,
    colorScheme: base.colorScheme.copyWith(primary: Lav.primary, secondary: Lav.primary, surface: Colors.white),
    appBarTheme: const AppBarTheme(
      backgroundColor: Colors.transparent,
      foregroundColor: Lav.ink,
      elevation: 0,
      scrolledUnderElevation: 0,
      centerTitle: false,
      titleTextStyle: TextStyle(color: Lav.ink, fontSize: 20, fontWeight: FontWeight.w800),
    ),
    cardTheme: CardThemeData(color: Colors.white, elevation: 0, margin: EdgeInsets.zero, shape: shape, shadowColor: Lav.primary.withValues(alpha: 0.08)),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: Lav.primary,
        minimumSize: const Size.fromHeight(52),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
        textStyle: const TextStyle(fontSize: 16, fontWeight: FontWeight.w800),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: Lav.primary,
        side: const BorderSide(color: Lav.line, width: 1.4),
        minimumSize: const Size(0, 46),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      ),
    ),
    textButtonTheme: TextButtonThemeData(style: TextButton.styleFrom(foregroundColor: Lav.primary, textStyle: const TextStyle(fontWeight: FontWeight.w700))),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: Colors.white,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(16), borderSide: const BorderSide(color: Lav.line)),
      enabledBorder: OutlineInputBorder(borderRadius: BorderRadius.circular(16), borderSide: const BorderSide(color: Lav.line)),
      focusedBorder: OutlineInputBorder(borderRadius: BorderRadius.circular(16), borderSide: const BorderSide(color: Lav.primary, width: 1.5)),
    ),
    chipTheme: base.chipTheme.copyWith(
      backgroundColor: Colors.white,
      selectedColor: Lav.primarySoft,
      side: const BorderSide(color: Lav.line),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20)),
      labelStyle: const TextStyle(color: Lav.ink, fontWeight: FontWeight.w600),
    ),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: Colors.white,
      indicatorColor: Colors.transparent,
      elevation: 0,
      height: 68,
      iconTheme: WidgetStateProperty.resolveWith((s) => IconThemeData(color: s.contains(WidgetState.selected) ? Lav.primaryDark : Lav.inkFaint, size: 26)),
      labelTextStyle: WidgetStateProperty.resolveWith((s) => TextStyle(
            fontSize: 12,
            fontWeight: s.contains(WidgetState.selected) ? FontWeight.w800 : FontWeight.w600,
            color: s.contains(WidgetState.selected) ? Lav.primaryDark : Lav.inkFaint,
          )),
    ),
    dividerTheme: const DividerThemeData(color: Lav.line, space: 1),
    listTileTheme: const ListTileThemeData(iconColor: Lav.primary),
  );
}

/// Lavender gradient behind every screen.
class LavenderBackground extends StatelessWidget {
  const LavenderBackground({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => DecoratedBox(
        decoration: const BoxDecoration(
          gradient: LinearGradient(begin: Alignment.topCenter, end: Alignment.bottomCenter, colors: [Lav.bgTop, Lav.bgBottom], stops: [0, 0.45]),
        ),
        child: child,
      );
}

/// Scaffold with the lavender gradient and a transparent app bar.
class LavScaffold extends StatelessWidget {
  const LavScaffold({super.key, this.title, this.appBar, this.actions, required this.body, this.bottom, this.bottomNavigationBar, this.floatingActionButton, this.bottomSheet});

  final String? title;
  final PreferredSizeWidget? appBar;
  final List<Widget>? actions;
  final Widget body;
  final PreferredSizeWidget? bottom;
  final Widget? bottomNavigationBar;
  final Widget? floatingActionButton;
  final Widget? bottomSheet;

  @override
  Widget build(BuildContext context) => LavenderBackground(
        child: Scaffold(
          backgroundColor: Colors.transparent,
          appBar: appBar ?? (title == null ? null : AppBar(title: Text(title!), actions: actions, bottom: bottom)),
          body: body,
          bottomNavigationBar: bottomNavigationBar,
          floatingActionButton: floatingActionButton,
          bottomSheet: bottomSheet,
        ),
      );
}

/// White rounded card with a soft violet shadow.
class SoftCard extends StatelessWidget {
  const SoftCard({super.key, required this.child, this.padding = const EdgeInsets.all(16), this.margin = EdgeInsets.zero, this.onTap, this.color = Colors.white});

  final Widget child;
  final EdgeInsetsGeometry padding;
  final EdgeInsetsGeometry margin;
  final VoidCallback? onTap;
  final Color color;

  @override
  Widget build(BuildContext context) => Padding(
        padding: margin,
        child: Material(
          color: color,
          borderRadius: BorderRadius.circular(22),
          shadowColor: Lav.primary.withValues(alpha: 0.10),
          elevation: 6,
          child: InkWell(borderRadius: BorderRadius.circular(22), onTap: onTap, child: Padding(padding: padding, child: child)),
        ),
      );
}

/// Round white icon button used in the header (bell, search…).
class RoundIconButton extends StatelessWidget {
  const RoundIconButton({super.key, required this.icon, required this.onTap, this.badge = 0, this.tooltip});

  final IconData icon;
  final VoidCallback onTap;
  final int badge;
  final String? tooltip;

  @override
  Widget build(BuildContext context) => Tooltip(
        message: tooltip ?? '',
        child: Material(
          color: Colors.white,
          shape: const CircleBorder(),
          elevation: 4,
          shadowColor: Lav.primary.withValues(alpha: 0.15),
          child: InkWell(
            customBorder: const CircleBorder(),
            onTap: onTap,
            child: SizedBox(
              width: 48,
              height: 48,
              child: Badge(isLabelVisible: badge > 0, label: Text('$badge'), backgroundColor: Lav.primary, child: Icon(icon, color: Lav.ink)),
            ),
          ),
        ),
      );
}

/// Icon in a pastel circle with a label underneath (quick actions, categories).
class CircleTile extends StatelessWidget {
  const CircleTile({super.key, required this.label, required this.icon, required this.onTap, this.index = 0, this.size = 56, this.bg, this.fg});

  final String label;
  final IconData icon;
  final VoidCallback onTap;
  final int index;
  final double size;
  final Color? bg;
  final Color? fg;

  @override
  Widget build(BuildContext context) => InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(16),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 4),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Container(
              width: size,
              height: size,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: bg ?? Lav.pastels[index % Lav.pastels.length],
                boxShadow: [BoxShadow(color: Lav.primary.withValues(alpha: 0.08), blurRadius: 10, offset: const Offset(0, 4))],
              ),
              child: Icon(icon, size: size * 0.46, color: fg ?? Lav.accents[index % Lav.accents.length]),
            ),
            const SizedBox(height: 8),
            Text(label, maxLines: 2, textAlign: TextAlign.center, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600, color: Lav.inkSoft, height: 1.15)),
          ]),
        ),
      );
}

/// "Title ........ See All" section header.
class LavSection extends StatelessWidget {
  const LavSection(this.title, {super.key, this.onSeeAll, this.action = 'See All'});

  final String title;
  final VoidCallback? onSeeAll;
  final String action;

  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.fromLTRB(20, 24, 12, 8),
        child: Row(children: [
          Expanded(child: Text(title, style: const TextStyle(fontSize: 21, fontWeight: FontWeight.w800, color: Lav.ink))),
          if (onSeeAll != null) TextButton(onPressed: onSeeAll, child: Text(action, style: const TextStyle(color: Lav.inkSoft, fontWeight: FontWeight.w700))),
        ]),
      );
}

/// Dismissible info banner ("Price compare. Pay less." style).
class InfoBanner extends StatelessWidget {
  const InfoBanner({super.key, required this.icon, required this.title, required this.body, this.onClose, this.onTap, this.trailing});

  final IconData icon;
  final String title;
  final String body;
  final VoidCallback? onClose;
  final VoidCallback? onTap;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => SoftCard(
        margin: const EdgeInsets.symmetric(horizontal: 16),
        onTap: onTap,
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Icon(icon, color: Lav.primary, size: 34),
          const SizedBox(width: 12),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w800, color: Lav.ink)),
              const SizedBox(height: 4),
              Text(body, style: const TextStyle(color: Lav.inkSoft, height: 1.3)),
            ]),
          ),
          ?trailing,
          if (onClose != null) InkWell(onTap: onClose, customBorder: const CircleBorder(), child: const Padding(padding: EdgeInsets.all(4), child: Icon(Icons.close, color: Lav.inkSoft))),
        ]),
      );
}

/// Promotional card with a gradient background ("OFF 20%" / "Hot deals").
class PromoCard extends StatelessWidget {
  const PromoCard({super.key, required this.kicker, required this.headline, required this.caption, required this.colors, required this.icon, this.onTap, this.width = 220});

  final String kicker;
  final String headline;
  final String caption;
  final List<Color> colors;
  final IconData icon;
  final VoidCallback? onTap;
  final double width;

  @override
  Widget build(BuildContext context) => InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(20),
        child: Container(
          width: width,
          padding: const EdgeInsets.all(16),
          decoration: BoxDecoration(borderRadius: BorderRadius.circular(20), gradient: LinearGradient(colors: colors, begin: Alignment.topLeft, end: Alignment.bottomRight)),
          child: Stack(children: [
            Positioned(right: -8, bottom: -10, child: Icon(icon, size: 92, color: Colors.white.withValues(alpha: 0.18))),
            Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisAlignment: MainAxisAlignment.spaceBetween, children: [
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text(kicker.toUpperCase(), style: const TextStyle(color: Colors.white70, fontSize: 12, fontWeight: FontWeight.w800, letterSpacing: 1)),
                Text(headline, maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Colors.white, fontSize: 26, fontWeight: FontWeight.w900, height: 1.05)),
              ]),
              Text(caption, maxLines: 2, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w600)),
            ]),
          ]),
        ),
      );
}

const promoGradients = [
  [Color(0xFF0F5132), Color(0xFF1E7B4F)],
  [Color(0xFF3A3640), Color(0xFF5E5868)],
  [Color(0xFF6D28D9), Color(0xFFA855F7)],
  [Color(0xFFBE123C), Color(0xFFF43F5E)],
];

/// Icon for a category slug.
IconData categoryIcon(String slug) => switch (slug) {
      'groceries' => Icons.rice_bowl_outlined,
      'fruits-vegetables' => Icons.eco_outlined,
      'dairy-bread-eggs' => Icons.egg_alt_outlined,
      'snacks' => Icons.cookie_outlined,
      'beverages' => Icons.local_cafe_outlined,
      'meat-fish' => Icons.set_meal_outlined,
      'household' => Icons.cleaning_services_outlined,
      'personal-care' => Icons.spa_outlined,
      'baby-care' => Icons.child_friendly_outlined,
      _ => Icons.category_outlined,
    };

/// Short display name for round category tiles.
String shortCategoryName(String name) => name.split(RegExp(r'\s*[&,]\s*')).first;
