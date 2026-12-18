import 'package:flutter/foundation.dart' show TargetPlatform, debugDefaultTargetPlatformOverride;
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/shared/theme/app_theme.dart';

const _expectedLinuxCjkFallback = <String>[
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

void main() {
  test('Linux themes set a deterministic CJK font fallback', () {
    debugDefaultTargetPlatformOverride = TargetPlatform.linux;
    try {
      final shadTheme = AppTheme.light();
      final materialTheme = AppTheme.materialLight();
      final fallback = shadTheme.typography.sans.fontFamilyFallback;

      expect(shadTheme.typography.sans.fontFamily, 'packages/shadcn_flutter/GeistSans');
      expect(fallback, _expectedLinuxCjkFallback);
      expect(fallback!.any((family) => family.startsWith('packages/')), isFalse);
      expect(materialTheme.textTheme.bodyMedium?.fontFamilyFallback, _expectedLinuxCjkFallback);
      expect(materialTheme.primaryTextTheme.bodyMedium?.fontFamilyFallback, _expectedLinuxCjkFallback);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('Windows themes keep the Microsoft YaHei UI fallback without regression', () {
    debugDefaultTargetPlatformOverride = TargetPlatform.windows;
    try {
      final shadTheme = AppTheme.light();
      final materialTheme = AppTheme.materialLight();

      expect(shadTheme.typography.sans.fontFamily, 'packages/shadcn_flutter/GeistSans');
      expect(shadTheme.typography.sans.fontFamilyFallback, const ['Microsoft YaHei UI']);
      expect(shadTheme.typography.sans.fontFamilyFallback!.any((family) => family.startsWith('packages/')), isFalse);
      expect(materialTheme.textTheme.bodyMedium?.fontFamilyFallback, const ['Microsoft YaHei UI']);
      expect(materialTheme.primaryTextTheme.bodyMedium?.fontFamilyFallback, const ['Microsoft YaHei UI']);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('macOS themes keep Flutter default font fallback', () {
    debugDefaultTargetPlatformOverride = TargetPlatform.macOS;
    try {
      final shadTheme = AppTheme.light();
      final materialTheme = AppTheme.materialLight();

      expect(shadTheme.typography.sans.fontFamilyFallback, isNull);
      expect(materialTheme.textTheme.bodyMedium?.fontFamilyFallback, isNull);
      expect(materialTheme.primaryTextTheme.bodyMedium?.fontFamilyFallback, isNull);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('Android themes keep platform font behavior', () {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    try {
      final shadTheme = AppTheme.light();
      final materialTheme = AppTheme.materialLight();

      expect(shadTheme.typography.sans.fontFamily, isNull);
      expect(shadTheme.typography.sans.fontFamilyFallback, isNull);
      expect(materialTheme.textTheme.bodyMedium?.fontFamilyFallback, isNull);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });
}
