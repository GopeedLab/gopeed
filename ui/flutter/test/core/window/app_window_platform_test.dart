import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/core/window/app_window_chrome.dart';
import 'package:gopeed/core/window/app_window_platform.dart';

void main() {
  group('parseWindowsBuildNumber', () {
    test('parses the build from Dart Windows version strings', () {
      expect(parseWindowsBuildNumber('"Windows 10 Pro" 10.0 (Build 19045)'), 19045);
      expect(parseWindowsBuildNumber('"Windows 11 Home" 10.0 (Build 22631)'), 22631);
      expect(parseWindowsBuildNumber('"Windows 11 Pro" 10.0 (Build 26100)'), 26100);
    });

    test('parses dotted build numbers from legacy version strings', () {
      expect(parseWindowsBuildNumber('Windows 10 Pro 10.0.19045'), 19045);
      expect(parseWindowsBuildNumber('Windows 11 Pro 10.0.22631'), 22631);
    });

    test('returns null for non-Windows and malformed version strings', () {
      expect(parseWindowsBuildNumber('Linux 7.0.0-48-generic #48-Ubuntu SMP'), isNull);
      expect(parseWindowsBuildNumber('Version 14.2.1 (Build 23C71)'), isNull);
      expect(parseWindowsBuildNumber('Windows 10 Pro'), isNull);
      expect(parseWindowsBuildNumber(''), isNull);
      expect(parseWindowsBuildNumber(null), isNull);
    });
  });

  group('supportsRoundedWindowCorners', () {
    test('rejects Windows 10 builds', () {
      expect(supportsRoundedWindowCorners('"Windows 10 Pro" 10.0 (Build 19045)'), isFalse);
      expect(supportsRoundedWindowCorners('"Windows 10 Home" 10.0 (Build 19044)'), isFalse);
      expect(supportsRoundedWindowCorners('Windows 10 Pro 10.0.19045'), isFalse);
    });

    test('accepts Windows 11 builds starting at 22000', () {
      expect(supportsRoundedWindowCorners('"Windows 11 Home" 10.0 (Build 21999)'), isFalse);
      expect(supportsRoundedWindowCorners('"Windows 11 Home" 10.0 (Build 22000)'), isTrue);
      expect(supportsRoundedWindowCorners('"Windows 11 Pro" 10.0 (Build 22631)'), isTrue);
      expect(supportsRoundedWindowCorners('"Windows 11 Pro" 10.0 (Build 26100)'), isTrue);
    });

    test('falls back to square corners when the build is unknown', () {
      expect(supportsRoundedWindowCorners(null), isFalse);
      expect(supportsRoundedWindowCorners('Linux 7.0.0-48-generic'), isFalse);
    });
  });

  group('AppWindowChrome.clipsRoundedCornersFor', () {
    test('clips only on Windows 11 desktop', () {
      expect(
        AppWindowChrome.clipsRoundedCornersFor(
          web: false,
          platform: TargetPlatform.windows,
          operatingSystemVersion: '"Windows 11 Pro" 10.0 (Build 22631)',
        ),
        isTrue,
      );
      expect(
        AppWindowChrome.clipsRoundedCornersFor(
          web: false,
          platform: TargetPlatform.windows,
          operatingSystemVersion: '"Windows 10 Pro" 10.0 (Build 19045)',
        ),
        isFalse,
      );
    });

    test('never clips on web or other platforms', () {
      const windows11 = '"Windows 11 Pro" 10.0 (Build 22631)';
      expect(
        AppWindowChrome.clipsRoundedCornersFor(
          web: true,
          platform: TargetPlatform.windows,
          operatingSystemVersion: windows11,
        ),
        isFalse,
      );
      expect(
        AppWindowChrome.clipsRoundedCornersFor(
          web: false,
          platform: TargetPlatform.macOS,
          operatingSystemVersion: windows11,
        ),
        isFalse,
      );
      expect(
        AppWindowChrome.clipsRoundedCornersFor(
          web: false,
          platform: TargetPlatform.linux,
          operatingSystemVersion: windows11,
        ),
        isFalse,
      );
    });
  });
}
