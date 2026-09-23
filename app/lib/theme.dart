import 'package:flutter/material.dart';

class NagaColors {
  static const paper = Color(0xFFFFFFFF);
  static const canvas = Color(0xFFEEF3F7);
  static const ice = Color(0xFFEAF6FF);
  static const ink = Color(0xFF080808);
  static const azure = Color(0xFF3BA7FF);
  static const azureDeep = Color(0xFF1E8AE8);
  static const muted = Color(0xFF5A6570);
  static const line = Color(0xFFD5E6F2);
}

class NagaShape {
  static const radius = 16.0;
  static const radiusSm = 12.0;

  static List<BoxShadow> lift({bool accent = false}) {
    return [
      BoxShadow(
        color: const Color(0x1408151C),
        blurRadius: 18,
        offset: const Offset(0, 8),
      ),
      BoxShadow(
        color: const Color(0x0A08151C),
        blurRadius: 4,
        offset: const Offset(0, 1),
      ),
      if (accent)
        BoxShadow(
          color: NagaColors.azure.withValues(alpha: 0.18),
          blurRadius: 22,
          offset: const Offset(0, 10),
        ),
    ];
  }
}

TextStyle nagaDisplay({
  double size = 28,
  FontWeight weight = FontWeight.w400,
  Color color = NagaColors.ink,
  double letterSpacing = 1.4,
}) {
  return TextStyle(
    fontFamily: 'NagaDisplay',
    fontSize: size,
    fontWeight: weight,
    color: color,
    letterSpacing: letterSpacing,
    height: 1.05,
  );
}

ThemeData nagaTheme() {
  const scheme = ColorScheme.light(
    primary: NagaColors.azureDeep,
    onPrimary: Colors.white,
    secondary: NagaColors.azure,
    onSecondary: NagaColors.ink,
    surface: NagaColors.paper,
    onSurface: NagaColors.ink,
    surfaceContainerLow: NagaColors.canvas,
    surfaceContainerHighest: NagaColors.ice,
    outline: NagaColors.line,
    outlineVariant: NagaColors.line,
    error: NagaColors.ink,
    onError: Colors.white,
    errorContainer: NagaColors.ice,
    onErrorContainer: NagaColors.ink,
  );

  final base = ThemeData(
    useMaterial3: true,
    brightness: Brightness.light,
    colorScheme: scheme,
    scaffoldBackgroundColor: NagaColors.canvas,
    fontFamily: 'NagaText',
    visualDensity: VisualDensity.comfortable,
  );

  return base.copyWith(
    textTheme: base.textTheme.apply(
      fontFamily: 'NagaText',
      bodyColor: NagaColors.ink,
      displayColor: NagaColors.ink,
    ),
    appBarTheme: const AppBarTheme(
      backgroundColor: NagaColors.canvas,
      foregroundColor: NagaColors.ink,
      elevation: 0,
      centerTitle: false,
    ),
    cardTheme: CardThemeData(
      color: NagaColors.paper,
      elevation: 0,
      margin: EdgeInsets.zero,
      shadowColor: const Color(0x1408151C),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(NagaShape.radius),
        side: const BorderSide(color: NagaColors.line),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: NagaColors.paper,
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      hintStyle: const TextStyle(color: NagaColors.muted),
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(NagaShape.radiusSm),
        borderSide: const BorderSide(color: NagaColors.line),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(NagaShape.radiusSm),
        borderSide: const BorderSide(color: NagaColors.line),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(NagaShape.radiusSm),
        borderSide: const BorderSide(color: NagaColors.azureDeep, width: 1.4),
      ),
    ),
    progressIndicatorTheme: const ProgressIndicatorThemeData(
      color: NagaColors.azureDeep,
      linearTrackColor: NagaColors.ice,
    ),
    dividerColor: NagaColors.line,
    iconTheme: const IconThemeData(color: NagaColors.ink),
  );
}
