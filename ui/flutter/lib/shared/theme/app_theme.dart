import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart' as material;
import 'package:flutter/painting.dart' show TextStyle;
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import 'app_palette.dart';
import 'app_theme_color.dart';

class AppTheme {
  const AppTheme._();

  // Flutter's automatic CJK fallback can select faces with mismatched weights
  // on Windows. Keep Geist for supported glyphs, but make the native Windows
  // UI font the deterministic fallback for Chinese text.
  static const _windowsFontFamilyFallback = <String>['Microsoft YaHei UI'];

  // Minimal Linux installs (arm64 Ubuntu images, containers) may not ship any
  // CJK font, so Flutter's automatic fallback renders Chinese as tofu boxes.
  // List the common Noto CJK, Source Han Sans, WenQuanYi, and Droid families
  // explicitly; the deb package depends on fonts-noto-cjk so the first entry
  // resolves on stock Ubuntu.
  static const _linuxFontFamilyFallback = <String>[
    'Noto Sans CJK SC',
    'Noto Sans CJK TC',
    'Noto Sans CJK HK',
    'Noto Sans CJK JP',
    'Noto Sans CJK KR',
    'Source Han Sans SC',
    'Source Han Sans CN',
    'WenQuanYi Zen Hei',
    'WenQuanYi Micro Hei',
    'Droid Sans Fallback',
  ];

  static List<String>? get _fontFamilyFallback {
    if (kIsWeb) return null;
    return switch (defaultTargetPlatform) {
      TargetPlatform.windows => _windowsFontFamilyFallback,
      TargetPlatform.linux => _linuxFontFamilyFallback,
      _ => null,
    };
  }

  static shad.Typography _typography() {
    if (defaultTargetPlatform == TargetPlatform.android) return _androidTypography;

    const typography = shad.Typography.geist();
    final fallback = _fontFamilyFallback;
    if (fallback == null) return typography;

    return typography.copyWith(
      // Do not pass `package` here: Flutter prefixes every fallback family
      // with the package name when it is set, including system font names.
      sans: () => TextStyle(fontFamily: 'packages/shadcn_flutter/GeistSans', fontFamilyFallback: fallback),
    );
  }

  static shad.ThemeData light([AppThemeColor themeColor = AppThemeColor.green]) {
    return _buildTheme(palette: AppPalette.lightFor(themeColor), brightness: Brightness.light);
  }

  static shad.ThemeData dark([AppThemeColor themeColor = AppThemeColor.green]) {
    return _buildTheme(palette: AppPalette.darkFor(themeColor), brightness: Brightness.dark);
  }

  static shad.ThemeData _buildTheme({required AppPalette palette, required Brightness brightness}) {
    return shad.ThemeData(
      colorScheme: shad.ColorScheme.fromColors(
        brightness: brightness,
        colors: {
          'background': palette.bg,
          'foreground': palette.textPrimary,
          'card': palette.cardBg,
          'cardForeground': palette.textPrimary,
          'popover': palette.sideBg,
          'popoverForeground': palette.textPrimary,
          'primary': palette.brand,
          'primaryForeground': palette.brandForeground,
          'secondary': palette.surfaceSoft,
          'secondaryForeground': palette.textPrimary,
          'muted': palette.surfaceSoft,
          'mutedForeground': palette.textSecondary,
          'accent': palette.inputBg,
          'accentForeground': palette.textPrimary,
          'destructive': palette.error,
          'destructiveForeground': palette.bg,
          'border': palette.border,
          'input': palette.border,
          'ring': palette.brand,
          'chart1': palette.brand,
          'chart2': palette.textSecondary,
          'chart3': palette.textMuted,
          'chart4': palette.surfaceSoft,
          'chart5': palette.cardHoverBg,
        },
      ),
      typography: _typography(),
      radius: 0.5,
      scaling: 1,
      surfaceBlur: 0,
      surfaceOpacity: 1,
      platform: defaultTargetPlatform,
    );
  }

  static const shad.Typography _androidTypography = shad.Typography.geist(
    sans: material.TextStyle(),
    mono: material.TextStyle(fontFamily: 'monospace'),
    inlineCode: material.TextStyle(fontFamily: 'monospace', fontSize: 14, fontWeight: material.FontWeight.w600),
  );

  static material.ThemeData materialLight([AppThemeColor themeColor = AppThemeColor.green]) {
    return _buildMaterialTheme(palette: AppPalette.lightFor(themeColor), brightness: Brightness.light);
  }

  static material.ThemeData materialDark([AppThemeColor themeColor = AppThemeColor.green]) {
    return _buildMaterialTheme(palette: AppPalette.darkFor(themeColor), brightness: Brightness.dark);
  }

  static material.ThemeData _buildMaterialTheme({required AppPalette palette, required Brightness brightness}) {
    final theme = material.ThemeData.from(
      colorScheme: material.ColorScheme.fromSeed(
        seedColor: palette.brand,
        brightness: brightness,
        surface: palette.bg,
        primary: palette.brand,
      ),
      useMaterial3: true,
    );
    final fallback = _fontFamilyFallback;
    return theme.copyWith(
      extensions: <material.ThemeExtension<dynamic>>[palette],
      textTheme: fallback != null ? theme.textTheme.apply(fontFamilyFallback: fallback) : theme.textTheme,
      primaryTextTheme: fallback != null
          ? theme.primaryTextTheme.apply(fontFamilyFallback: fallback)
          : theme.primaryTextTheme,
    );
  }
}
